package app.nxpress

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.ConnectivityManager
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import java.io.File
import java.net.ServerSocket
import java.security.SecureRandom

/** What the app runs: the program of NXPress (libnxpress.so), serving the page on this phone. */
object Engine {
    @Volatile var process: Process? = null
    @Volatile var port = 0
    @Volatile var token = ""
    private val lines = ArrayDeque<String>()

    fun running() = process?.isAlive == true

    @Synchronized fun add(line: String) { lines.addLast(line); while (lines.size > 200) lines.removeFirst() }
    @Synchronized fun log(): String = lines.joinToString("\n")
}

/**
 * Keeps the program alive while the app is away, so the work goes on: a service in the
 * foreground, with a notice, and a wake lock.
 */
class EngineService : Service() {
    private var wake: PowerManager.WakeLock? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            stopEngine()
            stopSelf()
            return START_NOT_STICKY
        }
        startInForeground()
        if (!Engine.running()) startEngine()
        return START_NOT_STICKY
    }

    override fun onDestroy() {
        stopEngine()
        wake?.takeIf { it.isHeld }?.release()
        super.onDestroy()
    }

    private fun startInForeground() {
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(NotificationChannel(CHANNEL, "NXPress running", NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        val stop = PendingIntent.getService(this, 1, Intent(this, EngineService::class.java).setAction(ACTION_STOP), PendingIntent.FLAG_IMMUTABLE)
        val notice = Notification.Builder(this, CHANNEL)
            .setSmallIcon(android.R.drawable.stat_notify_sync)
            .setContentTitle("NXPress")
            .setContentText("Running")
            .setContentIntent(open)
            .setOngoing(true)
            .addAction(Notification.Action.Builder(null, "Stop", stop).build())
            .build()
        if (Build.VERSION.SDK_INT >= 29) startForeground(NOTICE, notice, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        else startForeground(NOTICE, notice)
        if (wake == null) {
            wake = (getSystemService(POWER_SERVICE) as PowerManager).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "nxpress:engine")
        }
        if (wake?.isHeld == false) wake?.acquire(12 * 60 * 60 * 1000L)
    }

    private fun startEngine() {
        val binary = File(applicationInfo.nativeLibraryDir, "libnxpress.so")
        val port = ServerSocket(0).use { it.localPort }
        val token = ByteArray(16).also { SecureRandom().nextBytes(it) }.joinToString("") { "%02x".format(it) }
        val builder = ProcessBuilder(binary.absolutePath, "--android-server", port.toString(), token).redirectErrorStream(true)
        builder.environment()["HOME"] = filesDir.absolutePath
        builder.environment()["TMPDIR"] = cacheDir.absolutePath
        builder.environment()["NX_DNS"] = dnsServers()
        Engine.add("starting ${binary.name} on port $port")
        val started = builder.start()
        Engine.port = port
        Engine.token = token
        Engine.process = started
        Thread {
            started.inputStream.bufferedReader().useLines { it.forEach(Engine::add) }
            Engine.add("exit ${started.waitFor()}")
        }.start()
    }

    /** The servers of names of the network now in use: Go cannot read them from a file here. */
    private fun dnsServers(): String = try {
        val manager = getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val properties = manager.getLinkProperties(manager.activeNetwork)
        properties?.dnsServers?.joinToString(",") { it.hostAddress ?: "" }?.trim(',') ?: ""
    } catch (e: Exception) { "" }

    private fun stopEngine() {
        val running = Engine.process ?: return
        Engine.process = null
        running.destroy() // the program stops its work and removes the half written files
        Thread {
            // it is given time to do that
            for (i in 0 until 24) { if (!running.isAlive) return@Thread; Thread.sleep(500) }
            running.destroyForcibly()
        }.start()
    }

    companion object {
        const val ACTION_STOP = "app.nxpress.STOP"
        private const val CHANNEL = "engine"
        private const val NOTICE = 1
    }
}
