package app.cirrus

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log

/** Restarts the server after a reboot or app update, if it was running. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (!CirrusService.prefs(context).getBoolean(CirrusService.PREF_ENABLED, false)) return
        try {
            CirrusService.start(context)
        } catch (e: Exception) {
            // Some vendors block background starts until "Autostart" is
            // allowed for the app; the user can open the app to start it.
            Log.e(CirrusService.TAG, "could not start on boot", e)
        }
    }
}
