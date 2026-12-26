package app.vpsmonitor

import org.json.JSONObject
import java.io.File
import java.security.MessageDigest

private val versionPattern = Regex("(0|[1-9][0-9]{0,8})[.](0|[1-9][0-9]{0,8})[.](0|[1-9][0-9]{0,8})")

private fun newer(candidate: String, current: String): Boolean {
    require(candidate.matches(versionPattern) && current.matches(versionPattern))
    val a = candidate.split('.').map { it.toInt() }
    val b = current.split('.').map { it.toInt() }
    for (i in a.indices) if (a[i] != b[i]) return a[i] > b[i]
    return false
}

// A null result is reserved for a successful check of the installed version.
internal fun availableVersion(reply: String, current: String): String? {
    val json = JSONObject(reply)
    require(json.get("version") == current)
    return when (json.get("status")) {
        "current" -> {
            if (json.has("latest")) require(!newer(json.get("latest") as String, current))
            null
        }
        "available" -> (json.get("latest") as String).also { require(newer(it, current)) }
        else -> error("Update check failed")
    }
}

// Keep only the version and the verified digest across a trip to Android settings.
// Never restore a file path or a content URI from an intent or saved state.
internal class UpdatePackage(val version: String, val sha256: String) {
    init {
        require(version.matches(versionPattern) && sha256.matches(Regex("[0-9a-f]{64}")))
    }

    private val relative get() = "updates/$version/vps-monitoring-android.apk"

    fun verifiedFile(cache: File): File {
        val file = File(cache, relative)
        require(file.isFile && file.length() > 0 && file.canonicalFile == File(cache.canonicalFile, relative))
        val digest = MessageDigest.getInstance("SHA-256")
        file.inputStream().use { input ->
            val buffer = ByteArray(64 * 1024)
            while (true) {
                val count = input.read(buffer)
                if (count == -1) break
                digest.update(buffer, 0, count)
            }
        }
        require(digest.digest().joinToString("") { "%02x".format(it) } == sha256)
        return file
    }

    companion object {
        fun downloaded(reply: String, version: String, cache: File): UpdatePackage {
            val json = JSONObject(reply)
            require(json.get("status") == "downloaded")
            return UpdatePackage(version, json.get("sha256") as String).also {
                require(json.get("path") == File(cache, it.relative).absolutePath)
            }
        }
    }
}
