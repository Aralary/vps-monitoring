package app.vpsmonitor

import org.junit.Assert.*
import org.junit.Test

class XrayNamesTest {
    private val first = Server("a", "Тест", "https://a.example.invalid", "x".repeat(43))
    private val second = Server("b", "Тест", "https://b.example.invalid", "y".repeat(43))
    private val email = "test+one@example.invalid"
    private val directory = requireNotNull(XrayNames.parse("Клён = $email\r\nЛуна = work=two"))
    private val config = Configuration(listOf(first, second)).withNames(first, directory)
    private val sample = Accounts(55L, listOf("Клён", "Другой", "Луна"), 1)

    @Test fun listExpiresRelativeToTheSampleEvenIfTheNextRequestStalls() {
        assertEquals(30_000L, onlineRemaining(1000L, 0L))
        assertEquals(1_000L, onlineRemaining(1000L, 30_000L))
        assertEquals(0L, onlineRemaining(1000L, 31_000L))
        assertEquals(0L, onlineRemaining(1000L, 90_000L))
    }

    @Test fun onlyLocalStorageAndSelectedOnlineListGetNames() {
        val restored = Configuration.fromStored(config.storedConfig())
        assertFalse(restored.clientConfig().contains(email))
        assertFalse(restored.clientConfig().contains("local_xray_names"))
        assertFalse(restored.servers.first().json().toString().contains(email))
        assertFalse(directory.toString().contains(email))
        val named = restored.namesFor("a").resolve(sample)
        assertEquals(listOf(email, "Другой", "work=two"), named.names)
        assertEquals(55L, named.sampled)
        assertEquals(1, named.unlabeled)
        assertSame(sample, restored.namesFor("b").resolve(sample))
        assertSame(sample, restored.namesFor("missing").resolve(sample))
        assertSame(sample, restored.withNames(restored.servers.first(), XrayNames.empty).namesFor("a").resolve(sample))
    }

    @Test fun demoCannotUsePrivateLabelsEvenOnIdMatch() {
        val demo = Configuration(config.servers, demo = true)
        val example = demo.namesFor("a").resolve(sample)
        assertEquals("maple@example.invalid", example.names.first())
        assertFalse(email in example.names)
        assertEquals("demo", demo.clientConfig())
        assertSame(sample, Configuration(listOf(first)).namesFor("a").resolve(sample))
    }

    @Test fun namesFollowRenamesButDoNotTransferAcrossOrigins() {
        val row = config.servers.first()
        val renamed = requireNotNull(config.edited(row, "Второе имя", row.url, ""))
        assertEquals(email, renamed.namesFor(row.id).resolve(sample).names[0])
        val changed = requireNotNull(config.edited(row, "Тест", "https://c.example.invalid", "z".repeat(43)))
        assertFalse(changed.storedConfig().contains(email))
    }

    @Test fun invalidOrAmbiguousLabelsCannotMisidentifyAnAccount() {
        val equals = requireNotNull(XrayNames.parse("a=b = user=1"))
        val restored = requireNotNull(XrayNames.parse(equals.editorText()))
        assertEquals(listOf("a", "user=1"), restored.resolve(Accounts(1, listOf("a", "a=b"), 0)).names)
        for (text in listOf("bad", "= missing", "no name =", "a = 1\na = 2", "a = 1\nb = 1",
            "a=b=c", "a = b = c",
            "x = " + "a".repeat(257), "a = b\u202E", "a = b\u0000c")) {
            assertNull(XrayNames.parse(text))
        }
        val collision = requireNotNull(XrayNames.parse("Клён = Другой"))
        assertSame(sample, collision.resolve(sample))
        assertEquals(0, requireNotNull(XrayNames.parse("   ")).size)
    }
}
