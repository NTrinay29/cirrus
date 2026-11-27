package app.cirrus

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.wifi.WifiManager
import android.os.Build
import android.os.Environment
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import java.io.File

/**
 * Foreground service that runs the bundled Go server (libcirrus.so) as a
 * child process and restarts it if it ever exits. Holding a wake lock and
 * a Wi-Fi lock keeps the phone reachable while the screen is off.
 */
class CirrusService : Service() {

    @Volatile private var running = false
    @Volatile private var process: Process? = null
    private var supervisor: Thread? = null
    private var wakeLock: PowerManager.WakeLock? = null
    private var wifiLock: WifiManager.WifiLock? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            prefs(this).edit().putBoolean(PREF_ENABLED, false).apply()
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return START_NOT_STICKY
        }
        startInForeground()
        prefs(this).edit().putBoolean(PREF_ENABLED, true).apply()
        if (!running) {
            running = true
            acquireLocks()
            supervisor = Thread(::supervise, "cirrus-supervisor").also { it.start() }
        }
        return START_STICKY
    }

    override fun onDestroy() {
        running = false
        process?.destroy()
        supervisor?.interrupt()
        releaseLocks()
        super.onDestroy()
    }

    private fun supervise() {
        val bin = File(applicationInfo.nativeLibraryDir, "libcirrus.so")
        val dataDir = File(filesDir, "cirrus").apply { mkdirs() }
        var backoffMs = 1000L
        while (running) {
            val started = System.currentTimeMillis()
            try {
                val pb = ProcessBuilder(
                    bin.absolutePath,
                    "--data-dir", dataDir.absolutePath,
                    "--storage", defaultStorage(this).absolutePath,
                    "--platform", "android",
                    "--port", PORT.toString(),
                    "--background",
                ).redirectErrorStream(true)
                pb.environment()["HOME"] = filesDir.absolutePath
                pb.environment()["TMPDIR"] = cacheDir.absolutePath
                val p = pb.start()
                process = p
                p.inputStream.bufferedReader().forEachLine { Log.i(TAG, it) }
                val code = p.waitFor()
                Log.w(TAG, "server exited with code $code")
            } catch (e: InterruptedException) {
                break
            } catch (e: Exception) {
                Log.e(TAG, "failed to run server", e)
            }
            if (!running) break
            // Restart with backoff; reset it if the server ran for a while.
            if (System.currentTimeMillis() - started > 60_000) backoffMs = 1000L
            try { Thread.sleep(backoffMs) } catch (e: InterruptedException) { break }
            backoffMs = (backoffMs * 2).coerceAtMost(30_000L)
        }
    }

    private fun startInForeground() {
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(
            NotificationChannel(CHANNEL, "Cirrus server", NotificationManager.IMPORTANCE_LOW).apply {
                description = "Shown while your files are available from other devices"
                setShowBadge(false)
            }
        )
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val stop = PendingIntent.getService(
            this, 1, Intent(this, CirrusService::class.java).setAction(ACTION_STOP),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val n: Notification = Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.ic_stat_cloud)
            .setContentTitle("Cirrus is running")
            .setContentText("Your files are available from your other devices.")
            .setContentIntent(open)
            .setOngoing(true)
            .addAction(Notification.Action.Builder(null as android.graphics.drawable.Icon?, "Stop", stop).build())
            .build()
        if (Build.VERSION.SDK_INT >= 34) {
            startForeground(NOTIFICATION_ID, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(NOTIFICATION_ID, n)
        }
    }

    @Suppress("DEPRECATION")
    private fun acquireLocks() {
        val pm = getSystemService(PowerManager::class.java)
        wakeLock = pm.newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "cirrus:server").apply {
            setReferenceCounted(false)
            acquire()
        }
        val wm = applicationContext.getSystemService(WifiManager::class.java)
        val mode = if (Build.VERSION.SDK_INT >= 29) WifiManager.WIFI_MODE_FULL_LOW_LATENCY
        else WifiManager.WIFI_MODE_FULL_HIGH_PERF
        wifiLock = wm.createWifiLock(mode, "cirrus:wifi").apply {
            setReferenceCounted(false)
            acquire()
        }
    }

    private fun releaseLocks() {
        wakeLock?.takeIf { it.isHeld }?.release()
        wifiLock?.takeIf { it.isHeld }?.release()
    }

    companion object {
        const val TAG = "Cirrus"
        const val PORT = 8080
        const val CHANNEL = "server"
        const val NOTIFICATION_ID = 1
        const val ACTION_STOP = "app.cirrus.STOP"
        const val PREF_ENABLED = "enabled"

        fun prefs(ctx: Context) = ctx.getSharedPreferences("cirrus", Context.MODE_PRIVATE)

        /** True when the app may write to shared storage (e.g. /sdcard/Cirrus). */
        fun hasAllFilesAccess(ctx: Context): Boolean =
            if (Build.VERSION.SDK_INT >= 30) Environment.isExternalStorageManager()
            else ctx.checkSelfPermission(android.Manifest.permission.WRITE_EXTERNAL_STORAGE) ==
                android.content.pm.PackageManager.PERMISSION_GRANTED

        /**
         * Suggested storage folder for first-run setup: a visible "Cirrus"
         * folder in internal storage when allowed, otherwise the app's own
         * folder (which Android deletes if the app is uninstalled).
         */
        @Suppress("DEPRECATION")
        fun defaultStorage(ctx: Context): File =
            if (hasAllFilesAccess(ctx)) File(Environment.getExternalStorageDirectory(), "Cirrus")
            else File(ctx.getExternalFilesDir(null) ?: ctx.filesDir, "Cirrus")

        fun start(ctx: Context) {
            ctx.startForegroundService(Intent(ctx, CirrusService::class.java))
        }
    }
}
