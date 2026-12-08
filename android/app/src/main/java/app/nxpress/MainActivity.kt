package app.nxpress

import android.Manifest
import android.app.Activity
import android.app.AlertDialog
import android.app.NotificationChannel
import android.app.NotificationManager
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.provider.DocumentsContract
import android.provider.Settings
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.TextView
import android.widget.Toast
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL

/** The window of NXPress on Android: the page of the program, in a WebView, on this phone only. */
class MainActivity : Activity() {
    private lateinit var web: WebView
    private lateinit var status: TextView
    private val dark = Color.parseColor("#101216")
    private var pendingDialog: String? = null
    private var pendingMany = false
    private var started = false

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        window.statusBarColor = dark
        window.navigationBarColor = dark
        val root = FrameLayout(this).apply { setBackgroundColor(dark) }
        web = WebView(this).apply {
            setBackgroundColor(dark)
            visibility = View.INVISIBLE
            overScrollMode = View.OVER_SCROLL_NEVER
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            settings.mediaPlaybackRequiresUserGesture = false
            settings.cacheMode = WebSettings.LOAD_NO_CACHE
            addJavascriptInterface(Bridge(), "AndroidBridge")
            webViewClient = object : WebViewClient() {
                override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                    if (request.url.host == "127.0.0.1") return false
                    try { startActivity(Intent(Intent.ACTION_VIEW, request.url)) } catch (e: Exception) { /* no app for it */ }
                    return true
                }
                override fun onPageFinished(view: WebView, url: String) { view.visibility = View.VISIBLE; status.visibility = View.GONE }
            }
        }
        if (applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0) WebView.setWebContentsDebuggingEnabled(true)
        status = TextView(this).apply {
            setTextColor(Color.parseColor("#98a0ad")); textSize = 13f; gravity = Gravity.CENTER
            typeface = android.graphics.Typeface.MONOSPACE; setPadding(48, 48, 48, 48); text = "Starting NXPress"
        }
        root.addView(web, ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        root.addView(status, ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT))
        setContentView(root)

        if (Build.VERSION.SDK_INT >= 33 && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != android.content.pm.PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 2)
        }
        getSystemService(NotificationManager::class.java).createNotificationChannel(NotificationChannel("done", "Finished work", NotificationManager.IMPORTANCE_DEFAULT))
        askAccess()
        startEngine()
    }

    override fun onResume() { super.onResume() }

    private fun hasAccess() = Build.VERSION.SDK_INT < 30 || Environment.isExternalStorageManager()

    private fun askAccess() {
        if (hasAccess()) return
        if (Build.VERSION.SDK_INT >= 30) {
            AlertDialog.Builder(this)
                .setTitle("Allow access to files")
                .setMessage("NXPress needs access to all files to read and write your games and keys.")
                .setPositiveButton("Allow") { _, _ ->
                    startActivity(Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, Uri.parse("package:$packageName")))
                }
                .setNegativeButton("Not now", null)
                .show()
        } else {
            requestPermissions(arrayOf(Manifest.permission.READ_EXTERNAL_STORAGE, Manifest.permission.WRITE_EXTERNAL_STORAGE), 1)
        }
    }

    private fun startEngine() {
        if (started) return
        started = true
        startForegroundService(Intent(this, EngineService::class.java))
        Thread {
            // the program tells it serves by answering
            var ready = false
            for (i in 0 until 100) {
                if (Engine.port != 0 && ping()) { ready = true; break }
                if (Engine.process?.isAlive == false) break
                Thread.sleep(150)
            }
            runOnUiThread {
                if (ready) web.loadUrl("http://127.0.0.1:${Engine.port}/?t=${Engine.token}")
                else status.text = "NXPress did not start\n\n" + Engine.log().takeLast(1500)
            }
            // when the program ends, so does the window
            Engine.process?.waitFor()
            runOnUiThread { if (!isFinishing) finishAndRemoveTask() }
        }.start()
    }

    private fun ping(): Boolean = try {
        (URL("http://127.0.0.1:${Engine.port}/__nx/ping").openConnection() as HttpURLConnection).run {
            connectTimeout = 500; readTimeout = 500; setRequestProperty("X-NX-Token", Engine.token)
            responseCode == 200
        }
    } catch (e: Exception) { false }

    @Deprecated("Deprecated in Java")
    override fun onBackPressed() { moveTaskToBack(true) }

    // what the page asks of the system

    inner class Bridge {
        @JavascriptInterface fun copy(text: String) = runOnUiThread {
            (getSystemService(CLIPBOARD_SERVICE) as ClipboardManager).setPrimaryClip(ClipData.newPlainText("NXPress", text))
            if (Build.VERSION.SDK_INT < 33) Toast.makeText(this@MainActivity, "Copied", Toast.LENGTH_SHORT).show()
        }

        @JavascriptInterface fun openUrl(url: String) = runOnUiThread {
            try { startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) } catch (e: Exception) { /* no app for it */ }
        }

        @JavascriptInterface fun quit() = runOnUiThread {
            startService(Intent(this@MainActivity, EngineService::class.java).setAction(EngineService.ACTION_STOP))
            finishAndRemoveTask()
        }

        @JavascriptInterface fun notify(title: String, body: String) {
            val open = android.app.PendingIntent.getActivity(this@MainActivity, 0, Intent(this@MainActivity, MainActivity::class.java), android.app.PendingIntent.FLAG_IMMUTABLE)
            val notice = android.app.Notification.Builder(this@MainActivity, "done")
                .setSmallIcon(android.R.drawable.stat_sys_download_done).setContentTitle(title).setContentText(body)
                .setContentIntent(open).setAutoCancel(true).build()
            getSystemService(NotificationManager::class.java).notify(3, notice)
        }

        @JavascriptInterface fun barColor(css: String) {
            val numbers = Regex("\\d+(\\.\\d+)?").findAll(css).map { it.value.toFloat().toInt() }.toList()
            if (numbers.size < 3 || (numbers.size >= 4 && numbers[3] == 0)) return
            val color = Color.rgb(numbers[0], numbers[1], numbers[2])
            runOnUiThread {
                window.statusBarColor = color
                window.navigationBarColor = color
                web.setBackgroundColor(color)
                val light = (numbers[0] * 299 + numbers[1] * 587 + numbers[2] * 114) / 1000 > 150
                val flags = View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR or (if (Build.VERSION.SDK_INT >= 26) View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR else 0)
                window.decorView.systemUiVisibility = if (light) flags else 0
            }
        }

        /** A picker of files, folders or a place to save, for the page; its paths go back to it. */
        @JavascriptInterface fun dialog(json: String) = runOnUiThread {
            val options = JSONObject(json)
            pendingDialog = options.getString("id")
            pendingMany = options.getString("kind") == "openMany"
            val intent = when (options.getString("kind")) {
                "dir" -> Intent(Intent.ACTION_OPEN_DOCUMENT_TREE)
                "save" -> Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*")
                    .putExtra(Intent.EXTRA_TITLE, options.optString("name", "NXPress"))
                else -> Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*")
                    .putExtra(Intent.EXTRA_ALLOW_MULTIPLE, pendingMany)
            }
            startActivityForResult(intent, REQUEST_DIALOG)
        }
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(request: Int, result: Int, data: Intent?) {
        super.onActivityResult(request, result, data)
        if (request != REQUEST_DIALOG) return
        val id = pendingDialog ?: return
        pendingDialog = null
        val paths = JSONArray()
        if (result == RESULT_OK && data != null) {
            val uris = mutableListOf<Uri>()
            data.clipData?.let { clip -> for (i in 0 until clip.itemCount) uris.add(clip.getItemAt(i).uri) }
            if (uris.isEmpty()) data.data?.let { uris.add(it) }
            for (uri in uris) {
                val path = pathOf(uri)
                if (path != null) paths.put(path)
                else Toast.makeText(this, "Pick it from Internal storage or the SD card: this place has no path", Toast.LENGTH_LONG).show()
            }
        }
        web.evaluateJavascript("window.__nxDialogResult(${JSONObject.quote(id)}, $paths)", null)
    }

    /** A file or folder the picker gave, as the path the program opens (with the access to all files). */
    private fun pathOf(uri: Uri): String? {
        val id = try {
            if (DocumentsContract.isTreeUri(uri)) DocumentsContract.getTreeDocumentId(uri) else DocumentsContract.getDocumentId(uri)
        } catch (e: Exception) { return null }
        if (uri.authority == "com.android.externalstorage.documents") {
            val colon = id.indexOf(':')
            if (colon < 0) return null
            val volume = id.substring(0, colon)
            val rest = id.substring(colon + 1)
            val base = if (volume.equals("primary", true)) Environment.getExternalStorageDirectory().absolutePath else "/storage/$volume"
            return if (rest.isEmpty()) base else "$base/$rest"
        }
        if (id.startsWith("raw:")) return id.removePrefix("raw:")
        // the downloads and the gallery name the file by number: ask for its place
        return try {
            contentResolver.query(uri, arrayOf("_data"), null, null, null)?.use { if (it.moveToFirst()) it.getString(0) else null }
        } catch (e: Exception) { null }
    }

    companion object { const val REQUEST_DIALOG = 21 }
}
