package app.vpsmonitor

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.appwidget.AppWidgetProviderInfo
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.os.Bundle
import android.view.View
import android.widget.RemoteViews
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.OneTimeWorkRequest
import androidx.work.PeriodicWorkRequest
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import java.util.concurrent.TimeUnit
import kotlin.math.roundToInt

private const val REPEAT = "widget.periodic"
private const val NOW = "widget.manual"
private const val REFRESH = "app.vpsmonitor.REFRESH"
private const val FLAGS = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT

private fun Context.widgets() = AppWidgetManager.getInstance(this)
private fun Context.widgetIds() = widgets().getAppWidgetIds(ComponentName(this, MonitorWidget::class.java))
private fun Context.lockScreen(widget: Int): Boolean {
    val host = widgets().getAppWidgetOptions(widget).getInt(AppWidgetManager.OPTION_APPWIDGET_HOST_CATEGORY)
    return host and AppWidgetProviderInfo.WIDGET_CATEGORY_KEYGUARD != 0
}
fun Context.widgetServer(widget: Int) = preferences().getString("widget.$widget", null)

internal fun removedWidgets(prefs: Map<String, *>, removed: Set<String>): List<Int> =
    prefs.mapNotNull { (key, value) ->
        if (key.startsWith("widget.") && value is String && value in removed)
            key.removePrefix("widget.").toIntOrNull() else null
    }

class RefreshWorker(context: Context, params: WorkerParameters) : Worker(context, params) {
    override fun doWork(): Result {
        // Share the queue with settings and the open app, including token changes.
        Gateway.io.submit {
            if (!isStopped && applicationContext.widgetIds().isNotEmpty()) Gateway.refresh(applicationContext)
        }.get()
        return Result.success()
    }
}

class WidgetSetup : SecureActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val id = intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
        val result = Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, id)
        setResult(RESULT_CANCELED, result)
        if (widgets().getAppWidgetInfo(id)?.provider != ComponentName(this, MonitorWidget::class.java) ||
            lockScreen(id)) {
            finish()
            return
        }
        content.item(label("Сервер для виджета", 24, bold = true))
        Gateway.io.execute {
            val options = runCatching {
                val config = Store.load(this)
                if (config.demo) parseServers(mobile.Mobile.poll("demo")).map { it.id to "${it.name} · демо" }
                else config.servers.map { it.id to it.name }
            }.getOrDefault(emptyList())
            runOnUiThread {
                if (isDestroyed) return@runOnUiThread
                if (options.isEmpty()) content.item(label("Проверьте настройки в приложении", color = peach))
                options.forEach { (key, name) ->
                    content.item(action(name, key == widgetServer(id)) {
                        MonitorWidget.assign(this, id, key)
                        MonitorWidget.schedule(this, ensureRefresh = true)
                        setResult(RESULT_OK, result)
                        finish()
                    }, top = 14)
                }
            }
        }
    }
}

class MonitorWidget : AppWidgetProvider() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != REFRESH) {
            super.onReceive(context, intent)
            return
        }
        val widget = intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
        if (context.lockScreen(widget)) return
        val update = RemoteViews(context.packageName, R.layout.widget)
        update.setTextViewText(R.id.state, "Обновление…")
        context.widgets().partiallyUpdateAppWidget(widget, update)
        requestIfPlaced(context)
    }

    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) = schedule(context)

    override fun onAppWidgetOptionsChanged(context: Context, manager: AppWidgetManager, id: Int, options: Bundle) {
        if (context.lockScreen(id)) blank(context, id) else requestIfPlaced(context)
    }

    override fun onDeleted(context: Context, ids: IntArray) {
        val changes = context.preferences().edit()
        ids.forEach { changes.remove("widget.$it") }
        changes.apply()
    }

    override fun onDisabled(context: Context) {
        val work = WorkManager.getInstance(context)
        work.cancelUniqueWork(REPEAT)
        work.cancelUniqueWork(NOW)
    }

    companion object {
        fun schedule(context: Context, ensureRefresh: Boolean = false) {
            val task = PeriodicWorkRequest.Builder(RefreshWorker::class.java, 15, TimeUnit.MINUTES)
                .setInitialDelay(15, TimeUnit.MINUTES).build()
            WorkManager.getInstance(context)
                .enqueueUniquePeriodicWork(REPEAT, ExistingPeriodicWorkPolicy.KEEP, task)
            requestIfPlaced(context, ensureRefresh)
        }

        fun requestIfPlaced(context: Context, ensureRefresh: Boolean = false) {
            if (context.widgetIds().isEmpty()) return
            val task = OneTimeWorkRequest.Builder(RefreshWorker::class.java).build()
            // A finishing worker may already have published the previous binding.
            val policy = if (ensureRefresh) ExistingWorkPolicy.APPEND_OR_REPLACE else ExistingWorkPolicy.KEEP
            WorkManager.getInstance(context).enqueueUniqueWork(NOW, policy, task)
        }

        private fun layout(context: Context, widget: Int, setup: Boolean = false) =
            RemoteViews(context.packageName, R.layout.widget).apply {
                val open = Intent(context, if (setup) WidgetSetup::class.java else MainActivity::class.java)
                    .putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widget)
                    .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP)
                val refresh = Intent(context, MonitorWidget::class.java).setAction(REFRESH)
                    .putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widget)
                setOnClickPendingIntent(R.id.open, PendingIntent.getActivity(context, widget, open, FLAGS))
                setOnClickPendingIntent(R.id.refresh, PendingIntent.getBroadcast(context, widget, refresh, FLAGS))
            }

        @Synchronized
        fun assign(context: Context, widget: Int, key: String) {
            context.preferences().edit().putString("widget.$widget", key).apply()
            blank(context, widget, "Обновление…")
        }

        @Synchronized
        fun forgetServers(context: Context, removed: Set<String>) {
            if (removed.isEmpty()) return
            val prefs = context.preferences()
            val affected = removedWidgets(prefs.all, removed)
            val changes = prefs.edit()
            removed.forEach { id ->
                changes.remove("last.$id").remove("left.$id").remove("right.$id")
            }
            affected.forEach { changes.remove("widget.$it") }
            changes.apply()
            affected.forEach { widget ->
                if (context.lockScreen(widget)) {
                    blank(context, widget)
                } else {
                    val view = RemoteViews(context.packageName, R.layout.widget_empty)
                    val pick = Intent(context, WidgetSetup::class.java)
                        .putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widget)
                    view.setTextViewText(R.id.message, "Выберите VPS заново")
                    view.setOnClickPendingIntent(R.id.message, PendingIntent.getActivity(context, widget, pick, FLAGS))
                    context.widgets().updateAppWidget(widget, view)
                }
            }
        }

        // A separate layout prevents a launcher reapplying old metric values.
        @Synchronized
        private fun blank(context: Context, widget: Int, text: String = "Только на домашнем экране") {
            val view = RemoteViews(context.packageName, R.layout.widget_empty)
            view.setTextViewText(R.id.message, text)
            context.widgets().updateAppWidget(widget, view)
        }

        @Synchronized
        fun render(context: Context, result: Dashboard?) {
            val prefs = context.preferences()
            for (widget in context.widgetIds()) {
                if (context.lockScreen(widget)) {
                    blank(context, widget)
                    continue
                }
                val server = context.widgetServer(widget)
                val row = result?.server(server)
                val data = row?.snapshot
                val view = layout(context, widget, setup = row == null && result != null)
                val name = when {
                    result == null -> "Проверьте настройки"
                    row == null -> "Выберите VPS заново"
                    result.demo -> "${row.name} · демо"
                    else -> row.name
                }
                view.setTextViewText(R.id.title, name)
                view.setTextViewText(R.id.state, row?.let { "●  ${it.status.label}" } ?: "Нажмите для настройки")
                view.setTextColor(R.id.state, if (row?.status == Status.OK) mint else peach)
                val metrics = data?.metrics.orEmpty()
                val left = metrics.find { it.id == prefs.getString("left.$server", "cpu") } ?: data?.cpu
                val right = metrics.find { it.id == prefs.getString("right.$server", "ram") && it != left }
                    ?: listOfNotNull(data?.ram, data?.cpu).firstOrNull { it != left }
                view.slot(left, R.id.left_label, R.id.left_value, R.id.left_bar, "CPU")
                view.slot(right, R.id.right_label, R.id.right_value, R.id.right_bar, "RAM")
                view.setTextViewText(R.id.rx, "↓ ${number(data?.rx)} Мбит/с")
                view.setTextViewText(R.id.tx, "↑ ${number(data?.tx)} Мбит/с")
                view.setTextViewText(R.id.xray, "Xray · ${number(data?.accounts)} онлайн · ${number(data?.tcp)} TCP")
                view.setTextViewText(R.id.time, timestamp(row?.lastSample, true))
                context.widgets().updateAppWidget(widget, view)
            }
        }

        private fun RemoteViews.slot(metric: Metric?, label: Int, value: Int, bar: Int, fallback: String) {
            setTextViewText(label, metric?.label ?: fallback)
            setTextViewText(value, metric?.display ?: "—")
            setViewVisibility(bar, if (metric?.bar == true) View.VISIBLE else View.INVISIBLE)
            setProgressBar(bar, 100, metric?.value?.coerceIn(0.0, 100.0)?.roundToInt() ?: 0, false)
        }
    }
}
