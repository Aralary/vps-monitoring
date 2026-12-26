package app.vpsmonitor

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.security.MessageDigest

class UpdatePackageTest {
    @get:Rule val folder = TemporaryFolder()
    private val current = "1.0.1"
    private val latest = "1.0.2"

    private fun status(state: String, version: String) = JSONObject()
        .put("status", state).put("version", current).put("latest", version).toString()

    @Test fun distinguishesNoUpdateFromErrors() {
        assertNull(availableVersion(status("current", current), current))
        assertEquals(latest, availableVersion(status("available", latest), current))
        assertThrows(IllegalArgumentException::class.java) {
            availableVersion(status("available", latest), "1.0.0")
        }
        assertThrows(IllegalStateException::class.java) { availableVersion(status("error", latest), current) }
        assertThrows(IllegalArgumentException::class.java) { availableVersion(status("current", latest), current) }
    }

    @Test fun acceptsOnlyHigherNumericVersions() {
        assertEquals("1.0.10", availableVersion(
            """{"status":"available","version":"1.0.9","latest":"1.0.10"}""", "1.0.9"
        ))
        for (invalid in listOf(current, "0.9.9", "1.0.02", "1.1", "../1.0.2", "1.0.2/other", "1.0.2-beta")) {
            assertThrows(IllegalArgumentException::class.java) { availableVersion(status("available", invalid), current) }
        }
    }

    private fun download(file: File): JSONObject {
        val digest = MessageDigest.getInstance("SHA-256").digest(file.readBytes())
        return JSONObject().put("status", "downloaded").put("path", file.absolutePath)
            .put("sha256", digest.joinToString("") { "%02x".format(it) })
    }

    @Test fun checksDigestAgainBeforeUse() {
        val file = File(folder.newFolder("updates", latest), "vps-monitoring-android.apk")
        file.writeText("test package")
        val reply = download(file)
        val apk = UpdatePackage.downloaded(reply.toString(), latest, folder.root)
        assertEquals(file, apk.verifiedFile(folder.root))
        file.writeText("changed package")
        assertThrows(IllegalArgumentException::class.java) { apk.verifiedFile(folder.root) }
        assertThrows(IllegalArgumentException::class.java) { UpdatePackage(latest, "missing") }
    }

    @Test fun rejectsAnyPathOutsideTheExpectedVersionAndFilename() {
        val file = File(folder.newFolder("updates", latest), "vps-monitoring-android.apk")
        file.writeText("test package")
        val reply = download(file)
        assertThrows(IllegalArgumentException::class.java) {
            UpdatePackage.downloaded(reply.toString(), "1.1.0", folder.root)
        }
        for (path in listOf("other.apk", "updates/$latest/other.apk", "updates/$latest/../$latest/${file.name}")) {
            reply.put("path", File(folder.root, path).absolutePath)
            assertThrows(IllegalArgumentException::class.java) {
                UpdatePackage.downloaded(reply.toString(), latest, folder.root)
            }
        }
        assertThrows(IllegalArgumentException::class.java) {
            UpdatePackage.downloaded("""{"status":"error"}""", latest, folder.root)
        }
    }
}
