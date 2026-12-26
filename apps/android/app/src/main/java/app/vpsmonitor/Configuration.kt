package app.vpsmonitor

import org.json.JSONArray
import org.json.JSONObject
import java.net.URI
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.util.Base64
import java.util.UUID

// Avoid generated toString() for objects holding connection details.
class Server(
    val id: String, val name: String, val url: String, val token: String,
    val certificateDer: String = "", val xrayNames: XrayNames = XrayNames.empty
) {
    fun json(): JSONObject = JSONObject()
        .put("id", id).put("name", name).put("url", url).put("token", token)
        .apply { if (certificateDer.isNotEmpty()) put("certificate_der", certificateDer) }

    fun stored(): JSONObject = json().apply {
        if (xrayNames.size > 0) put("local_xray_names", xrayNames.editorText())
    }
}

// Check the profile format only. Go verifies the server name and validity during TLS.
private fun validCertificate(text: String): Boolean {
    if (text.isEmpty()) return true
    if (text.length > 64 * 1024) return false
    return runCatching {
        val der = Base64.getDecoder().decode(text)
        val cert = CertificateFactory.getInstance("X.509").generateCertificate(der.inputStream()) as X509Certificate
        cert.basicConstraints < 0 && cert.encoded.contentEquals(der) && Base64.getEncoder().encodeToString(der) == text
    }.getOrDefault(false)
}

class Configuration(val servers: List<Server> = emptyList(), val demo: Boolean = servers.isEmpty()) {
    private fun json() = JSONObject().put("servers", JSONArray(servers.map { it.json() }))
    fun clientConfig() = if (demo) "demo" else json().toString()
    fun storedConfig(): String = JSONObject().put("servers", JSONArray(servers.map { it.stored() }))
        .put("demo", demo).toString()

    fun withNames(server: Server, names: XrayNames) = Configuration(servers.map {
        if (it === server) Server(it.id, it.name, it.url, it.token, it.certificateDer, names) else it
    }, demo)

    fun namesFor(id: String): XrayNames = if (demo) XrayNames.examples
        else servers.singleOrNull { it.id == id }?.xrayNames ?: XrayNames.empty

    fun edited(old: Server?, name: String, url: String, token: String, certificateDer: String = ""): Configuration? {
        val retained = old?.takeIf {
            it.url.removeSuffix("/") == url.removeSuffix("/") && it.certificateDer == certificateDer
        }
        if (old != null && retained == null && (token.isBlank() || token == old.token)) return null
        val id = retained?.id ?: UUID.randomUUID().toString().replace("-", "")
        val server = Server(id, name, url, token.ifEmpty { retained?.token.orEmpty() }, certificateDer,
            retained?.xrayNames ?: XrayNames.empty)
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
            if (!validCertificate(server.certificateDer)) return "Нужен сертификат сервера в Base64 DER без заголовков PEM"
        }
        if (json().toString().toByteArray().size > 64 * 1024) return "Слишком большой список серверов"
        return null
    }

    companion object {
        internal fun parseServer(row: JSONObject, id: String): Server {
            val cert = if (row.has("certificate_der")) {
                row.getString("certificate_der").also { require(it.isNotEmpty()) }
            } else ""
            val labels = if (row.has("local_xray_names")) {
                requireNotNull(XrayNames.parse(row.getString("local_xray_names")))
            } else XrayNames.empty
            return Server(id, row.getString("name"), row.getString("url"), row.getString("token"),
                cert, labels)
        }

        fun fromStored(text: String): Configuration {
            val json = JSONObject(text)
            val array = json.getJSONArray("servers")
            val servers = List(array.length()) {
                val row = array.getJSONObject(it)
                parseServer(row, row.getString("id"))
            }
            return Configuration(servers, json.getBoolean("demo")).also { require(it.problem() == null) }
        }
    }
}
