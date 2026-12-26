package app.vpsmonitor

import org.junit.Assert.*
import org.junit.Test

class ConfigurationTest {
    private val origin = "https://example.invalid"
    private val synthetic = "x".repeat(43)
    private val server = Server("a", "А", origin, synthetic)

    @Test fun changingOriginSeversOnlyItsOwnWidgetBindings() {
        val other = Server("b", "Б", origin, "y".repeat(43))
        val config = Configuration(listOf(server, other), true)
        val updated = config.edited(server, "А", "https://new.invalid", "z".repeat(43))
        assertTrue(updated.demo)
        assertNotEquals(server.id, updated.servers.first().id)
        assertSame(other, updated.servers.last())
        val removed = config.removedBy(updated)
        assertEquals(setOf("a"), removed)
        val prefs = mapOf("widget.1" to "a", "widget.2" to "b", "widget.3" to "a", "left.b" to "a")
        assertEquals(listOf(1, 3), removedWidgets(prefs, removed))
    }

    @Test fun firstConnectionExitsDemoAndLaterEditsRespectTheSelectedMode() {
        val first = Configuration().edited(null, "А", origin, synthetic)
        assertFalse(first.demo)
        val demo = Configuration(listOf(server), true)
        val edited = demo.edited(server, "Новое имя", "$origin/", "y".repeat(43))
        assertTrue(edited.demo)
        assertEquals(server.id, edited.servers.single().id)
        assertTrue(demo.removedBy(edited).isEmpty())
        assertTrue(demo.edited(null, "Б", "https://other.invalid", "y".repeat(43)).demo)
    }

    @Test fun demoDoesNotUseStoredCredentials() {
        val config = Configuration(listOf(server), true)
        val restored = Configuration.fromStored(config.storedConfig())
        assertEquals("demo", restored.clientConfig())
        assertEquals("a", restored.servers.single().id)
        assertFalse(config.toString().contains(synthetic))
        assertFalse(server.toString().contains(synthetic))
    }

    @Test fun rejectUnsafeConfiguration() {
        val urls = listOf("http://example.invalid", "https://user@example.invalid",
            "$origin/path", "$origin?query", "$origin#fragment")
        for (url in urls) {
            assertNotNull(Configuration(listOf(Server("a", "А", url, synthetic))).problem())
        }
        assertNotNull(Configuration(listOf(server, Server("b", "Б", origin, synthetic))).problem())
        assertNotNull(Configuration(listOf(Server("b", "Б", origin, "short"))).problem())
        assertNull(Configuration(listOf(server)).problem())
    }

    @Test fun validateIdsAndUnicodeLabelsBeforeSaving() {
        fun invalid(id: String, name: String) = Configuration(listOf(Server(id, name, origin, synthetic))).problem()
        assertNotNull(invalid("Сервер", "А"))
        assertNotNull(invalid("a", "Между\u200Bсловами"))
        assertNotNull(invalid("a", "Я".repeat(49)))
        assertNull(invalid("a", "Город №1"))
    }
}
