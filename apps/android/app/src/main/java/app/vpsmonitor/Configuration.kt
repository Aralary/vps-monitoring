package app.vpsmonitor

import org.json.JSONArray
import org.json.JSONObject
import java.net.URI
import java.util.UUID

// Avoid generated toString() for objects holding connection details.
class Server(val id: String, val name: String, val url: String, val token: String) {
    fun json(): JSONObject = JSONObject()
        .put("id", id).put("name", name).put("url", url).put("token", token)

    fun sameOrigin(address: String) = url.removeSuffix("/") == address.removeSuffix("/")
}

class Configuration(val servers: List<Server> = emptyList(), val demo: Boolean = servers.isEmpty()) {
    private fun json() = JSONObject().put("servers", JSONArray(servers.map { it.json() }))
    fun clientConfig() = if (demo) "demo" else json().toString()
    fun storedConfig(): String = json().put("demo", demo).toString()

    fun edited(old: Server?, name: String, url: String, token: String): Configuration {
        val id = old?.takeIf { it.sameOrigin(url) }?.id ?: UUID.randomUUID().toString().replace("-", "")
        val server = Server(id, name, url, token)
        val updated = if (old == null) servers + server else servers.map { if (it.id == old.id) server else it }
        return Configuration(updated, demo && servers.isNotEmpty())
    }

    fun removedBy(next: Configuration): Set<String> =
        servers.map { it.id }.toSet() - next.servers.map { it.id }.toSet()

    fun problem(): String? {
        if (servers.size > 16) return "Можно подключить до 16 VPS"
        if (!demo && servers.isEmpty()) return "Добавьте VPS"
        if (servers.map { it.id }.distinct().size != servers.size) return "Повторяющийся сервер"
        if (servers.map { it.token }.distinct().size != servers.size) return "Для каждой VPS нужен отдельный токен"
        for (server in servers) {
            val name = server.name
            if (!server.id.matches(Regex("[a-z0-9_-]{1,32}"))) return "Ошибка идентификатора VPS"
            if (name.trim() != name || !name.matches(Regex("[\\p{L}\\p{N}\\p{P}\\p{S}\\p{M} ]{1,48}")) ||
                '\uFFFD' in name) return "Укажите короткое имя до 48 знаков"
            val uri = runCatching { URI(server.url) }.getOrNull()
            if (uri == null || uri.scheme != "https" || uri.host.isNullOrEmpty() ||
                uri.rawPath !in listOf("", "/") || uri.userInfo != null || uri.query != null ||
                uri.fragment != null || uri.port == 0 || uri.port > 65535 ||
                '%' in server.url || uri.rawAuthority.endsWith(':')) return "Нужен адрес HTTPS без пути, параметров и логина"
            if (!server.token.matches(Regex("[A-Za-z0-9_-]{43,128}"))) return "Проверьте формат токена"
        }
        if (json().toString().toByteArray().size > 64 * 1024) return "Слишком большой список серверов"
        return null
    }

    companion object {
        fun fromStored(text: String): Configuration {
            val json = JSONObject(text)
            val array = json.getJSONArray("servers")
            val servers = List(array.length()) {
                val row = array.getJSONObject(it)
                Server(row.getString("id"), row.getString("name"), row.getString("url"), row.getString("token"))
            }
            return Configuration(servers, json.getBoolean("demo")).also { require(it.problem() == null) }
        }
    }
}
