package app.vpsmonitor

import android.app.AlertDialog
import android.app.KeyguardManager
import android.appwidget.AppWidgetManager
import android.content.Intent
import android.net.ConnectivityManager
import android.net.Network
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.PowerManager
import android.view.Gravity
import android.widget.HorizontalScrollView
import android.widget.ImageView
import android.widget.LinearLayout

class MainActivity : SecureActivity() {
    private val clock = Handler(Looper.getMainLooper())
    private val history = History()
    private var windowEnd = 0L
    private val session = OnlineSession()
    private lateinit var privateArea: LinearLayout
    private var dashboard: Dashboard? = null
    private var selected: String? = null
    private var widget = AppWidgetManager.INVALID_APPWIDGET_ID
    private var active = false
    private var busy = false
    private var pending = false
    private var generation = 0
    private var tabsX = 0
    private var tabs: HorizontalScrollView? = null
    private var network: Network? = null
    private val connectivity by lazy { getSystemService(ConnectivityManager::class.java)!! }

    private val tick = Runnable { refresh() }
    private val expireAccounts = Runnable {
        privateArea.removeAllViews()
        privateArea.item(label(Status.STALE.label, color = peach))
    }
    private val networkMonitor = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(network: Network) = networkChanged(network)
        override fun onLost(network: Network) {
            if (network == this@MainActivity.network) networkChanged(null)
        }

        private fun networkChanged(next: Network?) {
            if (!active || network == next) return
            network = next
            generation++
            forgetAccounts()
            refresh()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        privateArea = panel()
        if (savedInstanceState == null) acceptIntent(intent) else {
            selected = savedInstanceState.getString("selected")
            widget = savedInstanceState.getInt("widget", AppWidgetManager.INVALID_APPWIDGET_ID)
        }
    }

    override fun onSaveInstanceState(outState: Bundle) {
        outState.putString("selected", selected)
        outState.putInt("widget", widget)
        super.onSaveInstanceState(outState)
    }

    private fun acceptIntent(intent: Intent) {
        forgetAccounts()
        generation++
        widget = intent.getIntExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID)
        if (widget != AppWidgetManager.INVALID_APPWIDGET_ID) {
            selected = widgetServer(widget)
            content.removeAllViews()
            content.item(label("Обновление…", 16, muted))
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        acceptIntent(intent)
        scroll.scrollTo(0, 0)
        if (active) refresh()
    }

    override fun onResume() {
        super.onResume()
        active = true
        content.removeAllViews()
        content.item(label("Обновление…", 16, muted))
        network = connectivity.activeNetwork
        connectivity.registerDefaultNetworkCallback(networkMonitor, clock)
        refresh()
    }

    override fun onPause() {
        active = false
        generation++
        pending = false
        clock.removeCallbacks(tick)
        connectivity.unregisterNetworkCallback(networkMonitor)
        forgetAccounts()
        val now = System.currentTimeMillis()
        dashboard?.servers?.forEach { history.record(it.copy(snapshot = null), now) }
        super.onPause()
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (!hasFocus && session.open) {
            forgetAccounts()
            if (active) render()
        }
    }

    private fun refresh() {
        if (!active) return
        clock.removeCallbacks(tick)
        if (busy) {
            pending = true
            return
        }
        busy = true
        val sequence = generation
        clock.postDelayed(tick, 5_000)
        Gateway.io.execute {
            val result = Gateway.refresh(applicationContext)
            clock.post {
                busy = false
                if (!active) return@post
                if (sequence == generation) {
                    dashboard = result
                    val servers = result?.servers.orEmpty()
                    windowEnd = System.currentTimeMillis()
                    history.update(servers, windowEnd)
                    if (widget != AppWidgetManager.INVALID_APPWIDGET_ID) {
                        val assignment = widgetServer(widget)
                        if (assignment != selected) forgetAccounts()
                        selected = assignment
                    } else if (servers.none { it.id == selected }) {
                        forgetAccounts()
                        selected = servers.firstOrNull()?.id
                    }
                    render()
                }
                if (pending) {
                    pending = false
                    refresh()
                }
            }
        }
    }

    private fun forgetAccounts() {
        clock.removeCallbacks(expireAccounts)
        session.close()
        if (this::privateArea.isInitialized) privateArea.removeAllViews()
    }

    private fun settings() {
        forgetAccounts()
        startActivity(Intent(this, SettingsActivity::class.java))
    }

    private fun render() {
        val servers = dashboard?.servers.orEmpty()
        val current = dashboard?.server(selected)
        tabsX = tabs?.scrollX ?: 0
        content.removeAllViews()
        if (current == null) {
            forgetAccounts()
            val missing = servers.isNotEmpty() && widget != AppWidgetManager.INVALID_APPWIDGET_ID
            content.item(label(if (missing) "Сервер виджета недоступен" else "Не удалось прочитать данные", 22, bold = true))
            if (missing) {
                content.item(action("Выбрать VPS для виджета", true) {
                    startActivity(Intent(this, WidgetSetup::class.java)
                        .putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, widget))
                }, top = 14)
            }
            content.item(label("Проверьте настройки подключения.", color = muted), top = 10)
            content.item(action("Мои серверы", true, ::settings), top = 16)
            content.item(action("Повторить") { refresh() }, top = 12)
            return
        }
        val serverTabs = row()
        servers.forEach { server ->
            val accent = if (server.status == Status.OK) mint else peach
            serverTabs.item(label("●  ${server.name}", 14, accent, true).apply {
                pad(15, 11)
                background = if (server.id == selected) box(teal, mint, 24) else box(surface, line, 24)
            }.tap {
                forgetAccounts()
                widget = AppWidgetManager.INVALID_APPWIDGET_ID
                selected = server.id
                scroll.scrollTo(0, 0)
                render()
            }, left = if (serverTabs.childCount > 0) 8 else 0)
        }
        val strip = HorizontalScrollView(this).apply {
            isHorizontalScrollBarEnabled = false
            addView(serverTabs)
            post { scrollTo(tabsX, 0) }
        }
        tabs = strip
        content.item(strip)
        content.item(row().apply {
            item(column().apply {
                item(label(current.name, 25, bold = true))
                val color = if (current.status == Status.OK) mint else peach
                item(label(widgetStatus(dashboard?.demo == true, current.status), 15, color), top = 3)
            }, 1f)
            item(ImageView(this@MainActivity).apply {
                setImageResource(R.drawable.refresh)
                pad(12, 12)
                contentDescription = "Обновить"
            }.tap { refresh() })
            item(action("VPS  ＋") { settings() }.apply { contentDescription = "Мои серверы" })
        }, top = 18)
        val whenSampled = current.lastSample?.let { "${timestamp(it)}   ·   ${age(it)}" } ?: "Нет успешных замеров"
        content.item(label(whenSampled, 13, muted), top = 10)
        if (servers.all { it.status == Status.OFFLINE }) {
            content.item(label("Все серверы недоступны. Проверьте сеть или VPN.", color = peach), top = 10)
        }

        val data = current.snapshot
        content.item(row().apply {
            item(summary(current, data?.cpu, "CPU", mint), 1f)
            item(summary(current, data?.ram, "RAM", violet), 1f, left = 10)
        }, top = 13)
        content.item(label("Графики за последние 5 минут  ·  ОЗУ ${data?.memory ?: "—"}", 12, muted), top = 7)
        content.item(row().apply {
            item(label("↓ ${number(data?.rx)} Мбит/с", 17, mint, true), 1f)
            item(label("↑ ${number(data?.tx)} Мбит/с", 17, violet, true), 1f, left = 10)
        }, top = 20)
        content.item(label(data?.link ?: "Интерфейс  —", 13, muted), top = 4)
        content.item(row().apply {
            background = box()
            pad(15, 15)
            item(label("Xray", 16, bold = true))
            item(label("${number(data?.accounts)} онлайн", 15, mint, true).apply {
                gravity = Gravity.CENTER
            }, 1f)
            item(label("${number(data?.tcp)} TCP", 14, muted))
            item(label(if (session.open) "⌃" else "›", 20), left = 12)
            contentDescription = "Кто онлайн. ${number(data?.accounts)} онлайн, ${number(data?.tcp)} TCP"
        }.tap {
            if (session.open) forgetAccounts() else session.show()
            render()
        }, top = 16)
        if (session.open) {
            content.item(privateArea, top = 12)
            updateAccounts(current)
        } else {
            content.item(label("Нажмите на Xray, чтобы посмотреть, кто онлайн", 12, muted), top = 6)
        }

        if (!data?.extra.isNullOrEmpty()) {
            content.item(label("Ещё показатели", 19, bold = true), top = 22)
            data?.extra?.forEach { metric ->
                content.item(extra(current, metric), top = 10)
            }
        }
        if (data != null) {
            content.item(action("Показатели виджета") { choose(current, data.metrics) }, top = 20)
        }
        content.item(action("Настроить серверы", dashboard?.demo == true, ::settings), top = 10)
    }

    private fun summary(server: ServerState, metric: Metric?, title: String, color: Int) = panel().apply {
        item(label(title, 14, muted))
        item(label(metric?.display ?: "—", 26, bold = true), top = 3)
        val points = history.points(server.id, title.lowercase())
        item(Plot(context, points, windowEnd, color, true), top = 8, height = 50)
    }

    private fun extra(server: ServerState, metric: Metric) = panel().apply {
        item(row().apply {
            item(label(metric.label, 16, bold = true), 1f)
            item(label(metric.display, 17, mint, true), left = 8)
        })
        if (metric.bar) {
            item(android.widget.ProgressBar(context, null, android.R.attr.progressBarStyleHorizontal).apply {
                progress = metric.value!!.toInt()
            }, top = 7, height = 8)
        } else if (metric.view == "sparkline") {
            val points = history.points(server.id, metric.id)
            item(Plot(context, points, windowEnd, violet, metric.unit == "%"), top = 8, height = 46)
        }
        item(label("Замер  ${timestamp(metric.sampled)}", 12, muted), top = 5)
    }

    private fun choose(server: ServerState, metrics: List<Metric>, first: Metric? = null) {
        val options = metrics.filter { it != first }
        val labels = options.map { "${it.label}    ${it.display}" }.toTypedArray()
        AlertDialog.Builder(this).setTitle(if (first == null) "Слева в виджете" else "Справа в виджете")
            .setItems(labels) { _, index ->
                val selected = options[index]
                if (first == null) choose(server, metrics, selected) else {
                    preferences().edit().putString("left.${server.id}", first.id)
                        .putString("right.${server.id}", selected.id).apply()
                    MonitorWidget.render(this, dashboard)
                }
            }.setNegativeButton("Отмена", null).create().showSecure()
    }

    private fun unlocked() = getSystemService(PowerManager::class.java)!!.isInteractive &&
        !getSystemService(KeyguardManager::class.java)!!.isDeviceLocked

    private fun updateAccounts(server: ServerState) {
        val snap = server.snapshot
        val time = snap?.accountsTime?.takeIf { snap.accounts != null && unlocked() }
        val ticket = session.next(server.id, time)
        if (time == null) {
            clock.removeCallbacks(expireAccounts)
            privateArea.removeAllViews()
            privateArea.item(label("Статистика Xray недоступна", color = peach))
            return
        }
        if (ticket == null) return
        clock.removeCallbacks(expireAccounts)
        privateArea.removeAllViews()
        privateArea.item(label("Запрашиваем список…", color = muted))
        Gateway.io.execute {
            val (state, accounts) = Gateway.online(applicationContext, server.id) {
                session.current(ticket) && unlocked()
            }
            clock.post {
                if (!active || !session.current(ticket) || !unlocked()) return@post
                privateArea.removeAllViews()
                if (accounts == null || accounts.sampled < ticket.sampled) {
                    val error = when (state) {
                        Status.FORBIDDEN -> "Нет права на просмотр списка"
                        Status.OK, Status.STALE, Status.UNAVAILABLE -> "Статистика Xray недоступна"
                        else -> state.label
                    }
                    privateArea.item(label(error, color = peach))
                    return@post
                }
                val remaining = onlineRemaining(accounts.sampled, System.currentTimeMillis())
                if (remaining == 0L) {
                    expireAccounts.run()
                    return@post
                }
                clock.postDelayed(expireAccounts, remaining)
                privateArea.item(label("Кто онлайн", 21, bold = true))
                privateArea.item(label(timestamp(accounts.sampled), 12, muted), top = 4)
                if (dashboard?.demo == true) {
                    privateArea.item(label("Это примеры. Для своего списка подключите VPS в настройках.", 13, muted), top = 8)
                }
                accounts.names.forEachIndexed { index, alias ->
                    privateArea.item(row().apply {
                        val initial = if (alias.isEmpty()) "?" else String(Character.toChars(alias.codePointAt(0))).uppercase()
                        item(label(initial, 16, if (index % 2 == 0) mint else violet, true).apply {
                            background = box(if (index % 2 == 0) teal else line, radius = 30)
                            gravity = Gravity.CENTER
                            minWidth = dp(38)
                        }, height = 38)
                        item(label(alias, 17), 1f, left = 12)
                        item(label("●", 13, mint))
                    }, top = 12)
                }
                if (accounts.unlabeled > 0) {
                    privateArea.item(label("Без подписи  ·  ${accounts.unlabeled}", 16, muted), top = 14)
                } else if (accounts.names.isEmpty()) {
                    privateArea.item(label("Сейчас никого нет", 16, muted), top = 14)
                }
            }
        }
    }
}
