package app.vpsmonitor

import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.net.URI
import java.util.UUID
import javax.crypto.Cipher
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec

internal object ProfileImport {
    private val header = "VPSMON1".toByteArray(Charsets.US_ASCII)
    private const val NONCE = 12
    private const val TAG = 16
    private val overhead = header.size + NONCE + TAG
    private val limit = overhead + 256 * 1024
    private val fields = setOf("name", "url", "token", "certificate_der", "local_xray_names")

    // A document provider may return an unknown or inaccurate size.
    fun read(input: InputStream): ByteArray {
        val buffer = ByteArray(8192)
        val out = ByteArrayOutputStream()
        while (true) {
            val n = input.read(buffer)
            if (n < 0) break
            require(n > 0 && out.size() + n <= limit)
            out.write(buffer, 0, n)
        }
        return out.toByteArray().also { checkEnvelope(it) }
    }

    private fun checkEnvelope(file: ByteArray) {
        require(file.size in (overhead + 1)..limit && header.indices.all { file[it] == header[it] })
    }

    private fun decrypt(file: ByteArray, code: String): ByteArray {
        checkEnvelope(file)
        val hex = code.filterNot { it == '-' || it.isWhitespace() }
        require(hex.matches(Regex("[0-9a-fA-F]{32}")))
        val key = ByteArray(16) { hex.substring(2 * it, 2 * it + 2).toInt(16).toByte() }
        try {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, SecretKeySpec(key, "AES"),
                GCMParameterSpec(TAG * 8, file, header.size, NONCE))
            cipher.updateAAD(header)
            val offset = header.size + NONCE
            return cipher.doFinal(file, offset, file.size - offset)
        } finally {
            key.fill(0)
        }
    }

    private fun endpoint(server: Server): Pair<String, Int> {
        val uri = URI(server.url)
        return uri.host.lowercase() to (if (uri.port == -1) 443 else uri.port)
    }

    fun merge(current: Configuration, file: ByteArray, code: String): Configuration {
        val clear = decrypt(file, code)
        val root = try {
            JSONObject(clear.decodeToString(throwOnInvalidSequence = true))
        } finally {
            clear.fill(0)
        }
        require(root.length() == 1)
        val rows = root.getJSONArray("servers")
        require(rows.length() in 1..16)
        val incoming = List(rows.length()) { i ->
            val row = rows.getJSONObject(i)
            require(row.keys().asSequence().all { it in fields && row.get(it) is String })
            Configuration.parseServer(row, UUID.randomUUID().toString().replace("-", ""))
        }
        require(Configuration(incoming).problem() == null)
        require(incoming.distinctBy(::endpoint).size == incoming.size)
        val saved = current.servers.map(::endpoint).toSet()
        val added = incoming.filterNot { endpoint(it) in saved }
        if (added.isEmpty()) return current
        return Configuration(current.servers + added).also { require(it.problem() == null) }
    }
}
