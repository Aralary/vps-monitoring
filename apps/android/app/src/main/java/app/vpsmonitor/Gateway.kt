package app.vpsmonitor

import android.content.Context
import mobile.Mobile
import java.util.concurrent.Executors

object Gateway {
    val io = Executors.newSingleThreadExecutor()

    // Both the widget and the foreground activity use the serial IO queue above.
    fun refresh(context: Context): Dashboard? {
        val result = runCatching {
            val config = Store.load(context)
            val servers = parseServers(Mobile.poll(config.clientConfig()))
            check(servers.isNotEmpty())
            val prefs = context.preferences()
            val changes = prefs.edit()
            val rows = servers.map {
                val key = "last.${it.id}"
                val sampled = it.snapshot?.sampled
                if (sampled != null) {
                    changes.putLong(key, sampled)
                    it
                } else {
                    it.copy(lastSample = prefs.getLong(key, 0L).takeIf { value -> value > 0 })
                }
            }
            changes.apply()
            Dashboard(config.demo, rows)
        }.getOrNull()
        MonitorWidget.render(context, result)
        return result
    }

    fun online(context: Context, id: String, visible: () -> Boolean): Pair<Status, Accounts?> {
        return runCatching {
            val config = Store.load(context)
            if (!visible()) return Status.UNAVAILABLE to null
            val (status, accounts) = parseAccounts(Mobile.online(config.clientConfig(), id), id)
            if (!visible()) return Status.UNAVAILABLE to null
            status to accounts?.let { config.namesFor(id).resolve(it) }
        }.getOrDefault(Status.INVALID to null)
    }
}
