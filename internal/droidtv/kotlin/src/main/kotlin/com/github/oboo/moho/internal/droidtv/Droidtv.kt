package com.github.oboo.moho.internal.droidtv

import android.app.UiModeManager
import android.content.ComponentName
import android.content.Intent
import android.content.Context
import android.content.pm.PackageInfo
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.Build
import android.provider.Settings
import androidx.core.content.FileProvider
import dev.mygo.*
import java.io.File
import java.net.Inet4Address
import java.net.Inet6Address

// What device the app runs on: a TV or not (as the Flutter app's
// MainActivity told its Dart side), and its address on the LAN.

fun makeDevice(): Device = AndroidDevice()

private class AndroidDevice : Device {
    override fun tv(): Boolean {
        val c = Native.context
        val ui = c.getSystemService(Context.UI_MODE_SERVICE) as UiModeManager
        return ui.currentModeType == Configuration.UI_MODE_TYPE_TELEVISION ||
            c.packageManager.hasSystemFeature(PackageManager.FEATURE_LEANBACK)
    }

    override fun dnsServers(): List<String> {
        val cm = Native.context.getSystemService(ConnectivityManager::class.java)
        val network = cm.activeNetwork ?: return emptyList()
        val caps = cm.getNetworkCapabilities(network) ?: return emptyList()
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) return emptyList()
        return cm.getLinkProperties(network)?.dnsServers?.mapNotNull { it.hostAddress }.orEmpty()
    }

    override fun linkIPv6(): Link {
        val none = Link("", emptyList())
        val cm = Native.context.getSystemService(ConnectivityManager::class.java)
        val network = cm.activeNetwork ?: return none
        val caps = cm.getNetworkCapabilities(network) ?: return none
        if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) return none
        val lp = cm.getLinkProperties(network) ?: return none
        val addrs = lp.linkAddresses.map { it.address }.filterIsInstance<Inet6Address>().mapNotNull { it.hostAddress }
        return Link(lp.interfaceName.orEmpty(), addrs)
    }

    @Suppress("DEPRECATION")
    override fun installUpdate(path: String): String {
        val activity = Native.activity ?: return "Return to the app and try the update again."
        val pm = activity.packageManager
        try {
            // MyGo's PathUserData is XDG_CONFIG_HOME (filesDir) plus the app label.
            val updates = File(activity.filesDir.canonicalFile, "${activity.applicationInfo.loadLabel(pm)}/updates")
            val apk = File(path).canonicalFile
            if (apk.parentFile != updates || apk.extension != "apk" || !apk.isFile) {
                return "invalid-apk: The downloaded update file could not be found."
            }
            val flags = if (Build.VERSION.SDK_INT >= 28) PackageManager.GET_SIGNING_CERTIFICATES else PackageManager.GET_SIGNATURES
            val archive = pm.getPackageArchiveInfo(apk.path, flags)
                ?: return "invalid-apk: Android could not read the downloaded APK."
            if (archive.packageName != activity.packageName) return "invalid-apk: The APK belongs to a different app."
            val installed = pm.getPackageInfo(activity.packageName, flags)
            if (archive.version() <= installed.version()) return "invalid-apk: The APK is not newer than the installed app."
            val signers = archive.signers()
            if (signers.isEmpty() || signers != installed.signers()) return "invalid-apk: The APK signer does not match the installed app."

            if (!pm.canRequestPackageInstalls()) {
                val settings = Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.fromParts("package", activity.packageName, null))
                try {
                    activity.startActivity(settings)
                } catch (_: android.content.ActivityNotFoundException) {
                    return "permission-manual"
                }
                return "permission-settings"
            }
            val uri = FileProvider.getUriForFile(activity, "${activity.packageName}.mygo.files", apk)
            val intent = Intent(Intent.ACTION_INSTALL_PACKAGE).setDataAndType(uri, "application/vnd.android.package-archive")
            val installer = pm.queryIntentActivities(intent, PackageManager.MATCH_DEFAULT_ONLY or PackageManager.MATCH_SYSTEM_ONLY)
                .firstOrNull()?.activityInfo ?: return "Android could not find a system package installer."
            intent.component = ComponentName(installer.packageName, installer.name)
            intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            activity.startActivity(intent)
            return "installer-opened"
        } catch (e: Exception) {
            return "Android could not open the update: ${e.localizedMessage ?: e.javaClass.simpleName}"
        }
    }

    @Suppress("DEPRECATION")
    private fun PackageInfo.version() = if (Build.VERSION.SDK_INT >= 28) longVersionCode else versionCode.toLong()

    @Suppress("DEPRECATION")
    private fun PackageInfo.signers() = (if (Build.VERSION.SDK_INT >= 28) signingInfo?.apkContentsSigners else signatures)
        ?.toSet().orEmpty()

    override fun lanAddress(): String {
        val cm = Native.context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        var best = ""
        var bestRank = Int.MAX_VALUE
        @Suppress("DEPRECATION")
        for (n in cm.allNetworks) {
            val caps = cm.getNetworkCapabilities(n) ?: continue
            if (caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) continue
            // Ethernet first, as a box's cable, then Wi-Fi.
            val rank = when {
                caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET) -> 0
                caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) -> 2
                else -> continue
            }
            val lp = cm.getLinkProperties(n) ?: continue
            for (la in lp.linkAddresses) {
                val a = la.address as? Inet4Address ?: continue
                if (a.isLoopbackAddress || a.isLinkLocalAddress || a.isMulticastAddress) continue
                val r = rank + if (a.isSiteLocalAddress) 0 else 1
                if (r < bestRank) {
                    best = a.hostAddress ?: continue
                    bestRank = r
                }
            }
        }
        return best
    }
}
