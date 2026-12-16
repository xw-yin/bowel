package com.github.oboo.moho.internal.droidvpn

import android.app.Activity
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.Build
import android.os.Bundle
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService

/**
 * Brings the VPN back after the phone starts (unless the user turned that
 * off) and after an update, the Flutter app's included: an update stops the
 * VPN, and the user did not.
 */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(c: Context, intent: Intent) {
        val want = when (intent.action) {
            Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_LOCKED_BOOT_COMPLETED -> Wanted.onBoot(c)
            Intent.ACTION_MY_PACKAGE_REPLACED -> Wanted.get(c)
            else -> false
        }
        if (want && VpnService.prepare(c) == null) startHeadless(c)
    }
}

/**
 * The Quick Settings tile: the VPN on or off, as the app's switch. The
 * manifest declares it as com.oboo.bowel.BowelTileService, its subclass,
 * in the VPN's process, so that it needs neither the main one nor Go.
 */
open class VpnTile : TileService() {
    override fun onStartListening() {
        TunService.onChange = ::refresh
        refresh()
    }

    override fun onStopListening() {
        TunService.onChange = null
    }

    override fun onClick() {
        if (isLocked) unlockAndRun(::toggle) else toggle()
    }

    private fun toggle() {
        when {
            TunService.running != null || TunService.instance != null -> {
                startService(Intent(this, TunService::class.java).setAction(TunService.ACTION_STOP))
            }
            // The consent dialog needs an activity, and the app has the switch.
            VpnService.prepare(this) != null -> openApp()
            else -> {
                Wanted.set(this, true, !java.io.File(noBackupFilesDir, "vpn.noboot").exists())
                if (!startHeadless(this)) openApp()
            }
        }
    }

    private fun openApp() {
        val app = packageManager.getLaunchIntentForPackage(packageName)?.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK) ?: return
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startActivityAndCollapse(PendingIntent.getActivity(this, 0, app, PendingIntent.FLAG_IMMUTABLE))
        } else {
            @Suppress("DEPRECATION")
            startActivityAndCollapse(app)
        }
    }

    // On any thread, as the VPN goes up or down.
    private fun refresh() {
        val tile = qsTile ?: return
        tile.state = if (TunService.running != null) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.updateTile()
    }
}

/** A long press on the tile opens the app. */
class TilePreferences : Activity() {
    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        packageManager.getLaunchIntentForPackage(packageName)?.let { startActivity(it) }
        finish()
    }
}
