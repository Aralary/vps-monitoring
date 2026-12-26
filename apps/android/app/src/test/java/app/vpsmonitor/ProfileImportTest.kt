package app.vpsmonitor

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test
import javax.crypto.Cipher
import javax.crypto.KeyGenerator

class ProfileImportTest {
    private val key = KeyGenerator.getInstance("AES").apply { init(128) }.generateKey()
    private val code = key.encoded.joinToString("") { "%02x".format(it) }
    private val origin = "https://one.invalid"
    private val first = JSONObject().put("name", "Один").put("url", origin).put("token", "a".repeat(43))
        .put("local_xray_names", "Луна = moon@example.invalid")
    private val second = JSONObject().put("name", "Два").put("url", "https://two.invalid")
        .put("token", "b".repeat(43))

    private fun pack(vararg rows: JSONObject): ByteArray {
        val clear = JSONObject().put("servers", JSONArray(rows.toList())).toString().toByteArray()
        val header = "VPSMON1".toByteArray()
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, key)
        cipher.updateAAD(header)
        return header + cipher.iv + cipher.doFinal(clear)
    }

    @Test fun importExitsDemoAndKeepsLabelsLocal() {
        val file = ProfileImport.read(pack(first, second).inputStream())
        val config = ProfileImport.merge(Configuration(), file, code.uppercase().chunked(4).joinToString("- "))
        assertFalse(config.demo)
        assertEquals(listOf("Один", "Два"), config.servers.map { it.name })
        assertEquals(1, config.servers.first().xrayNames.size)
        assertFalse(config.clientConfig().contains("moon@example.invalid"))
        assertTrue(config.storedConfig().contains("moon@example.invalid"))
        assertSame(config, ProfileImport.merge(config, file, code))
    }

    @Test fun restoringDeletedProfilePreservesEditsAndBindingsOfRemainingServer() {
        val file = pack(first, second)
        val old = ProfileImport.merge(Configuration(), file, code)
        val retained = Server("custom", "Мой", "https://ONE.invalid:443/", "c".repeat(43))
        val next = ProfileImport.merge(Configuration(listOf(retained)), file, code)
        assertSame(retained, next.servers.first())
        assertEquals("Два", next.servers.last().name)
        assertNotEquals(old.servers.last().id, next.servers.last().id)
    }

    @Test fun rejectsBadCodeAndDamagedFiles() {
        val file = pack(first)
        val wrongKey = (if (code.first() == '0') "1" else "0") + code.drop(1)
        for (invalid in listOf("", "z".repeat(32), code.drop(1), wrongKey)) {
            assertThrows(Exception::class.java) { ProfileImport.merge(Configuration(), file, invalid) }
        }
        for (index in listOf(0, 7, 19, file.lastIndex)) {
            val changed = file.clone()
            changed[index] = (changed[index].toInt() xor 1).toByte()
            assertThrows(Exception::class.java) { ProfileImport.merge(Configuration(), changed, code) }
        }
        for (invalid in listOf(file.copyOf(35), ByteArray(257 * 1024), first.toString().toByteArray())) {
            assertThrows(Exception::class.java) { ProfileImport.read(invalid.inputStream()) }
        }
    }

    @Test fun invalidEntryRejectsEntireImport() {
        for (bad in listOf("certificate_der" to "invalid", "url" to "http://two.invalid",
            "url" to origin, "id" to "overwrite", "token" to 123, "local_xray_names" to "unmapped",
            "token" to "a".repeat(43))) {
            val file = pack(first, JSONObject(second.toString()).put(bad.first, bad.second))
            assertThrows(Exception::class.java) { ProfileImport.merge(Configuration(), file, code) }
        }
    }
}
