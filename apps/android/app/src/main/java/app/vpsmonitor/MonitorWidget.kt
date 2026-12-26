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
private const val TEST_DATA = "app.vpsmonitor.TEST_DATA"
private const val FLAGS = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT

private fun Context.widgets() = AppWidgetManager.getInstance(this)
private fun Context.widgetIds() = widgets().getAppWidgetIds(ComponentName(this, MonitorWidget::class.java))
private fun Context.lockScreen(widget: Int): Boolean {
    val host = widgets().getAppWidgetOptions(widget).getInt(AppWidgetManager.OPTION_APPWIDGET_HOST_CATEGORY)
    return host and AppWidgetProviderInfo.WIDGET_CATEGORY_KEYGUARD != 0
}
private fun Context.canConfigure(widget: Int) =
    widgets().getAppWidgetInfo(widget)?.provider == ComponentName(this, MonitorWidget::class.java) && !lockScreen(widget)

fun Context.widgetServer(widget: Int) = preferences().getString("widget.$widget", null)

internal data class WidgetChoice(val id: String, val name: String, val demo: Boolean)

internal fun Configuration.widgetChoices(testServers: () -> List<ServerState>): List<WidgetChoice> =
    if (demo) testServers().map { WidgetChoice(it.id, it.name, true) }
    else servers.map { WidgetChoice(it.id, it.name, false) }

internal fun widgetStatus(demo: Boolean, status: Status?): String = when {
    status == null -> "Нажмите для настройки"
    demo && status == Status.OK -> "●  Тестовые данные"
    else -> "●  ${status.label}"
}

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
    private val id by lazy {
        intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
    }
    private val result by lazy { Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, id) }
    private var generation = 0

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setResult(RESULT_CANCELED, result)
    }

    override fun onResume() {
        super.onResume()
        load()
    }

    override fun onPause() {
        generation++
        super.onPause()
    }

    private fun load(selection: WidgetChoice? = null) {
        if (!canConfigure(id)) {
            finish()
            return
        }
        val request = ++generation
        content.removeAllViews()
        content.item(label("Сервер для виджета", 24, bold = true))
        val hint = label("Проверяем настройки…", color = muted)
        content.item(hint, top = 10)
        Gateway.io.execute {
            val options = runCatching {
                Store.load(this).widgetChoices { parseServers(mobile.Mobile.poll("demo")) }
            }.getOrDefault(emptyList())
            runOnUiThread {
                if (isFinishing || isDestroyed || request != generation) return@runOnUiThread
                if (!canConfigure(id)) {
                    finish()
                    return@runOnUiThread
                }
                // A server or the active mode may have changed while the picker was open.
                if (selection != null && selection in options) {
                    MonitorWidget.assign(this, id, selection.id)
                    MonitorWidget.schedule(this, ensureRefresh = true)
                    setResult(RESULT_OK, result)
                    finish()
                    return@runOnUiThread
                }
                hint.text = when {
                    options.isEmpty() -> "Проверьте настройки в приложении"
                    options.first().demo -> "Тестовые данные"
                    else -> "Выбор изменит только этот виджет"
                }
                if (options.isEmpty()) hint.setTextColor(peach)
                val current = widgetServer(id)
                options.forEach { option ->
                    val choice = action(option.name, option.id == current) { load(option) }
                    choice.isSelected = option.id == current
                    content.item(choice, top = 14)
                }
                content.item(action("Отмена") { finish() }, top = 20)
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
        if (!context.canConfigure(widget)) return
        val update = RemoteViews(context.packageName, R.layout.widget)
        // Keep the test data label visible until the previous sample is replaced.
        val progress = if (intent.getBooleanExtra(TEST_DATA, false)) R.id.time else R.id.state
        update.setTextViewText(progress, "Обновление…")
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

        private fun launch(context: Context, widget: Int, activity: Class<*>): PendingIntent {
            val intent = Intent(context, activity)
                .putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widget)
                .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP)
            // PendingIntent identity includes the component and request code, not extras.
            return PendingIntent.getActivity(context, widget, intent, FLAGS)
        }

        private fun layout(context: Context, widget: Int, setup: Boolean, demo: Boolean) =
            RemoteViews(context.packageName, R.layout.widget).apply {
                val pick = launch(context, widget, WidgetSetup::class.java)
                val refresh = Intent(context, MonitorWidget::class.java).setAction(REFRESH)
                    .putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widget)
                    .putExtra(TEST_DATA, demo)
                setOnClickPendingIntent(R.id.switch_server, pick)
                setOnClickPendingIntent(R.id.open, if (setup) pick else launch(context, widget, MainActivity::class.java))
                setOnClickPendingIntent(R.id.refresh, PendingIntent.getBroadcast(context, widget, refresh, FLAGS))
            }

        @Synchronized
        fun assign(context: Context, widget: Int, key: String) {
            if (context.widgetServer(widget) == key) return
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
            affected.forEach { widget -> blank(context, widget, "Выберите VPS заново") }
        }

        // A separate layout prevents a launcher reapplying old metric values.
        @Synchronized
        private fun blank(context: Context, widget: Int, text: String? = null) {
            val view = RemoteViews(context.packageName, R.layout.widget_empty)
            if (text != null && !context.lockScreen(widget)) {
                view.setTextViewText(R.id.message, text)
                view.setOnClickPendingIntent(R.id.message, launch(context, widget, WidgetSetup::class.java))
            } else {
                view.setTextViewText(R.id.message, "Только на домашнем экране")
                view.setOnClickPendingIntent(R.id.message, null)
            }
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
                val demo = result?.demo == true
                val view = layout(context, widget, setup = row == null && result != null, demo = demo)
                val name = when {
                    result == null -> "Проверьте настройки"
                    row == null -> "Выберите VPS заново"
                    else -> row.name
                }
                val state = widgetStatus(demo, row?.status)
                view.setTextViewText(R.id.title, name)
                view.setTextViewText(R.id.state, state)
                view.setContentDescription(R.id.switch_server, "$name. ${state.removePrefix("●  ")}. Выбрать сервер")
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
