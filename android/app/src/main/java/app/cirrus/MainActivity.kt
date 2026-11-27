package app.cirrus

import android.Manifest
import android.annotation.SuppressLint
import android.app.Activity
import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.PowerManager
import android.provider.Settings
import android.view.View
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Toast

/**
 * The app's only screen: a WebView showing the server's own web UI at
 * http://127.0.0.1:8080 (setup wizard, files, settings). Before that, it
 * walks the user through the permissions a home server needs.
 */
class MainActivity : Activity() {

    private lateinit var web: WebView
    private val handler = Handler(Looper.getMainLooper())
    private var fileCallback: ValueCallback<Array<Uri>>? = null
    private var loaded = false

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        web = WebView(this).apply {
            setBackgroundColor(Color.TRANSPARENT)
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.mediaPlaybackRequiresUserGesture = false
            settings.setSupportMultipleWindows(false) // target=_blank → same view → handled below
            webViewClient = Client()
            webChromeClient = Chrome()
            setDownloadListener { _, _, _, _, _ ->
                Toast.makeText(context, "Files are already on this phone, in your Cirrus folder.", Toast.LENGTH_LONG).show()
            }
        }
        setContentView(web)
    }

    override fun onResume() {
        super.onResume()
        nextSetupStep()
    }

    /** One permission prompt at a time; each is asked once. */
    private fun nextSetupStep() {
        val prefs = CirrusService.prefs(this)
        fun askedOnce(key: String): Boolean {
            if (prefs.getBoolean(key, false)) return true
            prefs.edit().putBoolean(key, true).apply()
            return false
        }

        // 1. Notifications (Android 13+): the always-on server notification.
        if (Build.VERSION.SDK_INT >= 33 &&
            checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED &&
            !askedOnce("asked_notif")
        ) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), REQ_NOTIF)
            return
        }

        // 2. Storage: so files live in a normal folder that survives uninstall.
        if (!CirrusService.hasAllFilesAccess(this) && !prefs.getBoolean("asked_storage", false)) {
            AlertDialog.Builder(this)
                .setTitle("Allow access to storage")
                .setMessage(
                    "Cirrus stores your files in a \"Cirrus\" folder on this phone, where you can also see " +
                        "them in your Files app. On the next screen, turn on \"Allow access to manage all files\"."
                )
                .setCancelable(false)
                .setPositiveButton("Continue") { _, _ ->
                    prefs.edit().putBoolean("asked_storage", true).apply()
                    requestStorage()
                }
                .setNegativeButton("Skip") { _, _ ->
                    prefs.edit().putBoolean("asked_storage", true).apply()
                    nextSetupStep()
                }
                .show()
            return
        }

        // 3. Battery: stop Android from freezing the server in the background.
        val pm = getSystemService(PowerManager::class.java)
        if (!pm.isIgnoringBatteryOptimizations(packageName) && !askedOnce("asked_battery")) {
            try {
                @SuppressLint("BatteryLife")
                val i = Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:$packageName"))
                startActivity(i)
                return
            } catch (e: ActivityNotFoundException) { /* some vendors lack this screen */ }
        }

        // All set: start the server and show the UI.
        CirrusService.start(this)
        if (!loaded) {
            loaded = true
            web.loadUrl(URL)
        }
    }

    private fun requestStorage() {
        if (Build.VERSION.SDK_INT >= 30) {
            val pkg = Uri.parse("package:$packageName")
            try {
                startActivity(Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, pkg))
            } catch (e: ActivityNotFoundException) {
                startActivity(Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION))
            }
        } else {
            requestPermissions(arrayOf(Manifest.permission.WRITE_EXTERNAL_STORAGE), REQ_STORAGE)
        }
    }

    override fun onRequestPermissionsResult(requestCode: Int, permissions: Array<out String>, grantResults: IntArray) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        nextSetupStep()
    }

    @Deprecated("Deprecated in Java")
    override fun onBackPressed() {
        if (web.canGoBack()) web.goBack() else @Suppress("DEPRECATION") super.onBackPressed()
    }

    @Deprecated("Deprecated in Java")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        @Suppress("DEPRECATION")
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode != REQ_FILES) return
        val cb = fileCallback ?: return
        fileCallback = null
        if (resultCode != RESULT_OK || data == null) {
            cb.onReceiveValue(null)
            return
        }
        val uris = mutableListOf<Uri>()
        data.clipData?.let { clip -> for (i in 0 until clip.itemCount) uris.add(clip.getItemAt(i).uri) }
        if (uris.isEmpty()) data.data?.let { uris.add(it) }
        cb.onReceiveValue(uris.toTypedArray())
    }

    private inner class Client : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            val uri = request.url
            if (uri.host == "127.0.0.1" || uri.host == "localhost") return false
            // Tailscale sign-in, public links etc. open in the real browser.
            try {
                startActivity(Intent(Intent.ACTION_VIEW, uri))
            } catch (e: ActivityNotFoundException) {
                Toast.makeText(this@MainActivity, "No browser found", Toast.LENGTH_SHORT).show()
            }
            return true
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            // The server may still be starting: retry shortly.
            if (request.isForMainFrame) {
                view.visibility = View.INVISIBLE
                handler.postDelayed({ view.loadUrl(URL) }, 700)
            }
        }

        override fun onPageFinished(view: WebView, url: String) {
            view.visibility = View.VISIBLE
        }
    }

    private inner class Chrome : WebChromeClient() {
        override fun onShowFileChooser(
            view: WebView,
            callback: ValueCallback<Array<Uri>>,
            params: WebChromeClient.FileChooserParams,
        ): Boolean {
            fileCallback?.onReceiveValue(null)
            fileCallback = callback
            val intent = Intent(Intent.ACTION_GET_CONTENT).apply {
                addCategory(Intent.CATEGORY_OPENABLE)
                type = "*/*"
                putExtra(Intent.EXTRA_ALLOW_MULTIPLE, params.mode == WebChromeClient.FileChooserParams.MODE_OPEN_MULTIPLE)
            }
            return try {
                @Suppress("DEPRECATION")
                startActivityForResult(Intent.createChooser(intent, "Choose files"), REQ_FILES)
                true
            } catch (e: ActivityNotFoundException) {
                fileCallback = null
                false
            }
        }
    }

    companion object {
        const val URL = "http://127.0.0.1:${CirrusService.PORT}/"
        const val REQ_NOTIF = 1
        const val REQ_STORAGE = 2
        const val REQ_FILES = 3
    }
}
