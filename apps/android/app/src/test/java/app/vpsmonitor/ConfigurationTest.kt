package app.vpsmonitor

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test

class ConfigurationTest {
    private val origin = "https://example.invalid"
    private val synthetic = "x".repeat(43)
    private val server = Server("a", "А", origin, synthetic)
    // Public test certificate for example.invalid. No private key is required.
    private val certificate = "MIIBRzCB7qADAgECAggVDV3pwAoQXzAKBggqhkjOPQQDAjAaMRgwFgYDVQQDEw9leGFtcGxlLmludmFs" +
        "aWQwHhcNMjUwMTAxMDAwMDAwWhcNMzUwMTAxMDAwMDAwWjAaMRgwFgYDVQQDEw9leGFtcGxlLmludmFsaWQwWTATBgcqhkjO" +
        "PQIBBggqhkjOPQMBBwNCAASK1DsF43ncLMLZcx3va2lDsFAyyIWo0U3NVDjhCowKX2olXuyYNE5oxPxnkDoa82LTYOJMI4cin" +
        "bOyAYaCQm5dox4wHDAaBgNVHREEEzARgg9leGFtcGxlLmludmFsaWQwCgYIKoZIzj0EAwIDSAAwRQIhANFTxYR3yBQIiLinlRA" +
        "3ND0oHvB+kFcF/qMA595pisT6AiARKBcBlwgIaTebHlOxqcFQ9Zgw4QxT14rb5qj29eaeZA=="

    @Test fun optionalCertificatePreservesOldProfilesAndOnlyAppliesToItsServer() {
        val config = Configuration(listOf(server))
        assertFalse(config.storedConfig().contains("certificate_der"))
        assertEquals("", Configuration.fromStored(config.storedConfig()).servers.single().certificateDer)
        val pair = requireNotNull(config.edited(null, "Б", origin, "y".repeat(43), certificate))
        val restored = Configuration.fromStored(pair.storedConfig())
        val profiles = JSONObject(restored.clientConfig()).getJSONArray("servers")
        assertFalse(profiles.getJSONObject(0).has("certificate_der"))
        assertEquals(certificate, profiles.getJSONObject(1).getString("certificate_der"))
        assertEquals("demo", Configuration(restored.servers, true).clientConfig())
    }

    @Test fun trustChangesRequireFreshTokenAndWidgetBinding() {
        val profile = Server("a", "А", origin, synthetic, certificate)
        val config = Configuration(listOf(profile))
        val renamed = requireNotNull(config.edited(profile, "Б", "$origin/", "", certificate))
        assertEquals(profile.id, renamed.servers.single().id)
        assertEquals(synthetic, renamed.servers.single().token)
        for (oldToken in listOf("", synthetic)) {
            assertNull(config.edited(profile, "А", origin, oldToken, ""))
            assertNull(config.edited(profile, "А", origin, oldToken, certificate.reversed()))
            assertNull(Configuration(listOf(server)).edited(server, "А", origin, oldToken, certificate))
            assertNull(config.edited(profile, "А", "https://new.invalid", oldToken, certificate))
        }
        val reset = requireNotNull(config.edited(profile, "А", origin, "z".repeat(43), ""))
        assertEquals(setOf(profile.id), config.removedBy(reset))
        assertFalse(reset.clientConfig().contains("certificate_der"))
        val added = requireNotNull(reset.edited(reset.servers.single(), "А", origin, "w".repeat(43), certificate))
        assertNotEquals(reset.servers.single().id, added.servers.single().id)
    }

    @Test fun malformedCertificatesAreNotSilentlyDropped() {
        for (text in listOf("YWJjZA==", "-----BEGIN CERTIFICATE-----", certificate.trimEnd('='), "$certificate\n")) {
            val bad = Configuration(listOf(Server("a", "А", origin, synthetic, text)))
            assertNotNull(bad.problem())
            assertThrows(IllegalArgumentException::class.java) { Configuration.fromStored(bad.storedConfig()) }
        }
    }

    @Test fun changingOriginSeversOnlyItsOwnWidgetBindings() {
        val other = Server("b", "Б", origin, "y".repeat(43))
        val config = Configuration(listOf(server, other), true)
        val updated = requireNotNull(config.edited(server, "А", "https://new.invalid", "z".repeat(43)))
        assertTrue(updated.demo)
        assertNotEquals(server.id, updated.servers.first().id)
        assertSame(other, updated.servers.last())
        val removed = config.removedBy(updated)
        assertEquals(setOf("a"), removed)
        val prefs = mapOf("widget.1" to "a", "widget.2" to "b", "widget.3" to "a", "left.b" to "a")
        assertEquals(listOf(1, 3), removedWidgets(prefs, removed))
    }

    @Test fun firstConnectionExitsDemoAndLaterEditsRespectTheSelectedMode() {
        val first = requireNotNull(Configuration().edited(null, "А", origin, synthetic))
        assertFalse(first.demo)
        val demo = Configuration(listOf(server), true)
        val edited = requireNotNull(demo.edited(server, "Новое имя", "$origin/", "y".repeat(43)))
        assertTrue(edited.demo)
        assertEquals(server.id, edited.servers.single().id)
        assertTrue(demo.removedBy(edited).isEmpty())
        assertTrue(requireNotNull(demo.edited(null, "Б", "https://other.invalid", "y".repeat(43))).demo)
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
