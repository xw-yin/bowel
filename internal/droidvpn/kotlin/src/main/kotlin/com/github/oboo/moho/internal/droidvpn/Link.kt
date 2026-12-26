package com.github.oboo.moho.internal.droidvpn

import android.app.Service
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Message
import android.os.Messenger
import android.os.PowerManager
import android.os.RemoteException
import android.os.SystemClock
import android.util.Log
import dev.mygo.HostImpl
import java.io.File
import java.io.IOException
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException
import java.util.concurrent.atomic.AtomicLong

// The app's two processes. The VPN (TunService), the core it runs, the tile
// and the boot receiver are in ":vpn", a small process with no Go and no
// window: when the system needs memory, or a phone's cleaner ends the app, it
// is the large main process that goes, and the phone's traffic keeps flowing.
// The two talk through Messengers: TunService binds to LinkService, in the
// main process, for as long as it lives, which also has Android start a main
// process that was ended again. The Flutter app had the same (its Link.kt).

private const val TAG = "droidvpn"

/** What the Messengers carry. */
internal object Msg {
    /** :vpn → main: where the VPN stands; replyTo is TunService's Messenger. */
    const val STATE = 1
    /** :vpn → main: an event for Go (VPN.OnEvent). */
    const val EVENT = 2
    /** :vpn → main: how the start KEY_ID went. Comes after the STATE it made. */
    const val STARTED = 3
    /** :vpn → main: the service is gone. */
    const val GONE = 4

    /** main → :vpn: run the core (RunRequest). */
    const val RUN = 10
    /** main → :vpn: end the core and the VPN. */
    const val SHUT = 11
    /** main → :vpn: what the notification says. */
    const val STATUS = 12

    const val KEY_PID = "pid"
    const val KEY_ALWAYS_ON = "alwaysOn"
    const val KEY_EXIT = "exit"
    const val KEY_EVENT = "event"
    const val KEY_ID = "id"
    const val KEY_ERROR = "error"
    /** The service was on its way out: ask its successor. */
    const val KEY_BUSY = "busy"
}

/** A core to run on a VPN, as it crosses to ":vpn". */
internal class RunRequest(val id: Long, val o: Options, val c: Core) {
    fun bundle() = Bundle().apply {
        putLong(Msg.KEY_ID, id)
        putString("session", o.session)
        putInt("mtu", o.mtu)
        putStringArray("excluded", o.excluded.toTypedArray())
        putString("ownerSocket", o.ownerSocket)
        putString("bin", c.bin)
        putStringArray("args", c.args.toTypedArray())
        putString("dir", c.dir)
        putStringArray("env", c.env.toTypedArray())
        putString("log", c.log)
    }

    companion object {
        fun of(b: Bundle): RunRequest {
            fun list(k: String) = b.getStringArray(k)?.toList().orEmpty()
            fun text(k: String) = b.getString(k).orEmpty()
            return RunRequest(
                b.getLong(Msg.KEY_ID),
                Options(text("session"), b.getInt("mtu"), list("excluded"), text("ownerSocket")),
                Core(text("bin"), list("args"), text("dir"), list("env"), text("log")),
            )
        }
    }
}

internal fun Status.bundle() = Bundle().apply {
    putStringArray("status", arrayOf(text, big, subText, nextMode, nextLabel, stopLabel))
}

internal fun statusOf(b: Bundle): Status? {
    val s = b.getStringArray("status") ?: return null
    return if (s.size == 6) Status(s[0], s[1], s[2], s[3], s[4], s[5]) else null
}

/**
 * The main process's end, which TunService binds to. Bound, this process
 * keeps the VPN's priority; ended all the same, Android starts it again for
 * the binding, and Go with it, which takes the running core over.
 */
class LinkService : Service() {
    private val messenger = Messenger(Handler(Looper.getMainLooper()) { VpnLink.receive(it); true })

    override fun onBind(intent: Intent): IBinder {
        HostImpl.startHeadless(applicationContext) // nothing when Go runs
        return messenger.binder
    }
}

/** What the main process knows of the VPN, and how it asks for things. */
internal object VpnLink {
    private class State(val pid: Long, val alwaysOn: Boolean, val exit: String)
    private class Started(val pid: Long, val error: String?, val busy: Boolean)

    private val lock = Object()
    private var peer: Messenger? = null
    private var state: State? = null
    private var ended = "" // how the last core did: its service goes right after it, and state with it
    private var shown: Status? = null
    private var asked: Pair<Long, CompletableFuture<Started>>? = null
    private val ids = AtomicLong(SystemClock.elapsedRealtimeNanos())

    val up: Boolean get() = synchronized(lock) { (state?.pid ?: 0) != 0L }
    val alwaysOn: Boolean get() = synchronized(lock) { state?.alwaysOn ?: false }

    /** On the main thread. */
    fun receive(m: Message) {
        val b = m.data
        when (m.what) {
            Msg.STATE -> m.replyTo?.let { attach(it, State(b.getLong(Msg.KEY_PID), b.getBoolean(Msg.KEY_ALWAYS_ON), b.getString(Msg.KEY_EXIT).orEmpty())) }
            Msg.EVENT -> b.getString(Msg.KEY_EVENT)?.let(Events::emit)
            Msg.STARTED -> synchronized(lock) {
                val a = asked
                if (a != null && a.first == b.getLong(Msg.KEY_ID)) {
                    a.second.complete(Started(b.getLong(Msg.KEY_PID), b.getString(Msg.KEY_ERROR), b.getBoolean(Msg.KEY_BUSY)))
                }
            }
            Msg.GONE -> m.replyTo?.let(::lost)
        }
    }

    private fun attach(p: Messenger, s: State) {
        val new = synchronized(lock) {
            val new = peer?.binder != p.binder
            if (new) {
                peer = p
                shown = null
            }
            state = s
            if (s.pid == 0L) ended = s.exit
            lock.notifyAll()
            new
        }
        if (!new) return
        try {
            p.binder.linkToDeath({ lost(p) }, 0)
        } catch (_: RemoteException) {
            lost(p)
        }
    }

    // The service said it is gone, or its process died, and the core with it.
    private fun lost(p: Messenger) = synchronized(lock) {
        if (peer?.binder != p.binder) return@synchronized
        peer = null
        state = null
        lock.notifyAll()
    }

    private fun send(what: Int, data: Bundle = Bundle()): Boolean {
        val p = synchronized(lock) { peer } ?: return false
        return try {
            p.send(Message.obtain(null, what).apply { this.data = data })
            true
        } catch (e: RemoteException) {
            lost(p)
            false
        }
    }

    /** Runs the core on a new VPN, and returns its pid. Not on the main thread. */
    fun start(c: Context, o: Options, core: Core): Long {
        val deadline = SystemClock.elapsedRealtime() + START_TIMEOUT
        while (true) {
            val r = RunRequest(ids.incrementAndGet(), o, core)
            val answer = CompletableFuture<Started>()
            synchronized(lock) {
                asked = r.id to answer
                ended = ""
            }
            try {
                // A service that waits for this (the tile's, the phone's
                // start) is asked over the link: Android may refuse a start
                // from the background.
                if (!send(Msg.RUN, r.bundle())) {
                    val i = Intent(c, TunService::class.java).setAction(TunService.ACTION_RUN).putExtras(r.bundle())
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) c.startForegroundService(i) else c.startService(i)
                }
                val got = answer.get(maxOf(1, deadline - SystemClock.elapsedRealtime()), TimeUnit.MILLISECONDS)
                if (!got.busy) {
                    got.error?.let { throw IOException(it) }
                    return got.pid
                }
            } catch (e: TimeoutException) {
                // Given up on: one that comes up late would carry the phone's
                // traffic to a core nobody asked for.
                shut(c)
                throw IOException("the VPN service did not answer")
            } finally {
                synchronized(lock) { if (asked?.first == r.id) asked = null }
            }
            // The service is ending: its successor can be asked once it has.
            synchronized(lock) {
                if (peer != null) lock.wait(BUSY_WAIT)
            }
            if (SystemClock.elapsedRealtime() > deadline) throw IOException("the VPN service did not end")
            Thread.sleep(BUSY_PAUSE)
        }
    }

    /**
     * Waits until the core pid has ended, and says how it did, "" when not
     * known. Before TunService has bound (this process was ended while the
     * core ran on), the process list tells.
     */
    fun await(pid: Long): String = synchronized(lock) {
        while (true) {
            val s = state
            if (s != null && s.pid != pid) return s.exit
            if (s == null && !File("/proc/$pid").exists()) return ended
            lock.wait(if (s != null) 0 else UNLINKED_POLL)
        }
        @Suppress("UNREACHABLE_CODE") ""
    }

    fun shut(c: Context) {
        if (send(Msg.SHUT)) return
        if (synchronized(lock) { asked } == null) return // none runs that was not linked
        try {
            c.startService(Intent(c, TunService::class.java).setAction(TunService.ACTION_SHUT))
        } catch (e: Exception) {
            Log.w(TAG, "shut", e)
        }
    }

    /** Sends the notification's text on, when it changed and the screen is on. */
    fun notify(c: Context, s: Status) {
        if (!c.getSystemService(PowerManager::class.java).isInteractive) return
        synchronized(lock) {
            if (peer == null || s == shown) return
            shown = s
        }
        send(Msg.STATUS, s.bundle())
    }

    private const val START_TIMEOUT = 20_000L
    private const val BUSY_WAIT = 3_000L
    private const val BUSY_PAUSE = 50L
    private const val UNLINKED_POLL = 1_000L
}
