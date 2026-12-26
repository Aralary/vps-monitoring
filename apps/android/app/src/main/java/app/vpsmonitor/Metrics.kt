package app.vpsmonitor

import org.json.JSONArray
import org.json.JSONObject
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

private val locale = Locale.forLanguageTag("ru-RU")
fun number(value: Number?): String = when {
    value == null -> "—"
    value.toDouble() == value.toLong().toDouble() -> value.toLong().toString()
    else -> String.format(locale, "%.1f", value.toDouble()).removeSuffix(",0")
}

fun timestamp(ms: Long?, compact: Boolean = false): String {
    if (ms == null) return "—"
    val pattern = if (compact) "dd.MM HH:mm" else "dd MMM · HH:mm:ss"
    return DateTimeFormatter.ofPattern(pattern, locale)
        .withZone(ZoneId.systemDefault()).format(Instant.ofEpochMilli(ms))
}

fun age(ms: Long?, now: Long = System.currentTimeMillis()): String {
    if (ms == null) return ""
    val seconds = ((now - ms) / 1000).coerceAtLeast(0)
    return when {
        seconds < 5 -> "сейчас"
        seconds < 60 -> "$seconds с назад"
        seconds < 3600 -> "${seconds / 60} мин назад"
        seconds < 86400 -> "${seconds / 3600} ч назад"
        else -> "${seconds / 86400} дн. назад"
    }
}

enum class Status(val label: String) {
    OK("На связи"),
    OFFLINE("Нет связи"),
    AUTH("Проверьте токен"),
    FORBIDDEN("Нет доступа"),
    TLS("Ошибка TLS"),
    STALE("Данные устарели"),
    UNAVAILABLE("Сборщик недоступен"),
    INVALID("Ошибка данных");

    companion object {
        fun from(json: JSONObject): Status =
            entries.firstOrNull { it.name.lowercase() == json.optString("status") } ?: INVALID
    }
}

data class Metric(
    val id: String,
    val label: String,
    val unit: String,
    val value: Double?,
    val view: String,
    val sampled: Long?
) {
    val display: String get() = if (value == null) "—" else "${number(value)} $unit".trimEnd()
    val bar: Boolean get() = view == "bar" && unit == "%" && value != null && value in 0.0..100.0
}

data class Snapshot(
    val sampled: Long,
    val cpu: Metric,
    val ram: Metric,
    val memory: String,
    val rx: Double?,
    val tx: Double?,
    val link: String,
    val accounts: Int?,
    val accountsTime: Long?,
    val tcp: Int?,
    val extra: List<Metric>
) {
    val metrics get() = listOf(cpu, ram) + extra
}

data class ServerState(
    val id: String,
    val name: String,
    val status: Status,
    val snapshot: Snapshot?,
    val lastSample: Long? = snapshot?.sampled
)

class Dashboard(val demo: Boolean, val servers: List<ServerState>) {
    // Widget assignments always resolve by local ID, even after reorder/removal.
    fun server(id: String?): ServerState? = servers.singleOrNull { it.id == id }
}

// This response belongs exclusively to the currently visible list.
class Accounts(val sampled: Long, val names: List<String>, val unlabeled: Int)

private fun JSONObject.time(key: String) =
    runCatching { Instant.parse(getString(key)).toEpochMilli() }.getOrNull()

private fun JSONObject.numberAt(key: String) =
    (opt(key) as? Number)?.toDouble()?.takeIf { it.isFinite() }

private fun JSONObject.count(key: String) =
    numberAt(key)?.takeIf { it >= 0 && it == it.toInt().toDouble() }?.toInt()

private fun extras(array: JSONArray?): List<Metric> {
    if (array == null) return emptyList()
    val seen = mutableSetOf<String>()
    return buildList {
        for (i in 0 until array.length()) {
            val item = array.optJSONObject(i) ?: continue
            val id = item.opt("id") as? String ?: continue
            val label = item.opt("label") as? String ?: continue
            val unit = item.opt("unit") as? String ?: continue
            val value = item.numberAt("value")
            val sampled = item.time("sampled_at")
            if (!item.has("value") || (!item.isNull("value") && (value == null || sampled == null))) continue
            if (id.isBlank() || label.isBlank() || !seen.add(id)) continue
            add(Metric("extra/$id", label, unit, value, item.optString("view"), sampled))
        }
    }
}

private fun snapshot(json: JSONObject): Snapshot? {
    val sampled = json.time("sampled_at") ?: return null
    val ram = json.optJSONObject("memory")
    val net = json.optJSONObject("network")
    val xray = json.optJSONObject("xray")
    fun gib(key: String) = number(ram?.numberAt(key)?.div(1073741824.0))
    return Snapshot(
        sampled,
        Metric("cpu", "CPU", "%", json.numberAt("cpu_percent"), "bar", sampled),
        Metric("ram", "RAM", "%", ram?.numberAt("used_percent"), "bar", sampled),
        "${gib("used_bytes")} из ${gib("total_bytes")} ГиБ",
        net?.numberAt("rx_bytes_per_sec")?.div(125000.0),
        net?.numberAt("tx_bytes_per_sec")?.div(125000.0),
        when (net?.optString("state")) {
            "up" -> "Интерфейс активен"
            "down" -> "Интерфейс отключён"
            else -> "Состояние интерфейса неизвестно"
        },
        xray?.count("online_accounts"), xray?.time("accounts_sampled_at"),
        xray?.count("established_tcp"), extras(json.optJSONArray("extra_metrics"))
    )
}

fun parseServers(raw: String): List<ServerState> {
    val items = JSONArray(raw)
    return List(items.length()) { i ->
        val item = items.getJSONObject(i)
        val status = Status.from(item)
        val data = if (status == Status.OK) item.optJSONObject("metrics")?.let(::snapshot) else null
        val effective = if (status == Status.OK && data == null) Status.INVALID else status
        ServerState(item.getString("id"), item.getString("name"), effective, data)
    }
}

fun parseAccounts(raw: String, server: String): Pair<Status, Accounts?> {
    val item = JSONObject(raw)
    if (item.getString("id") != server) return Status.INVALID to null
    val status = Status.from(item)
    if (status != Status.OK) return status to null
    val data = item.getJSONObject("online")
    val sampled = data.time("accounts_sampled_at") ?: return Status.INVALID to null
    val names = data.getJSONArray("aliases")
    val count = data.count("unlabeled_count") ?: return Status.INVALID to null
    if (names.length() + count != data.count("online_accounts")) return Status.INVALID to null
    return status to Accounts(sampled, List(names.length()) { names.getString(it) }, count)
}
