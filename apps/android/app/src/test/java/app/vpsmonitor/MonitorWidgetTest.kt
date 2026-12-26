package app.vpsmonitor

import org.junit.Assert.*
import org.junit.Test

class MonitorWidgetTest {
    private val saved = Server("a", "Fin-VPS", "https://example.invalid", "x".repeat(43))

    @Test fun changingModeInvalidatesEvenAnIdenticallyNamedChoice() {
        val live = Configuration(listOf(saved)).widgetChoices { error("Live picker requested test data") }
        val test = Configuration(listOf(saved), demo = true).widgetChoices {
            listOf(ServerState("a", "Fin-VPS", Status.OK, null), ServerState("b", "Neth-VPS", Status.OK, null))
        }
        assertEquals(listOf(WidgetChoice("a", "Fin-VPS", false)), live)
        assertEquals(listOf("Fin-VPS", "Neth-VPS"), test.map { it.name })
        assertTrue(test.all { it.demo })
        assertFalse(live.single() in test)
        assertFalse(test.first() in live)
    }

    @Test fun removedServerIsNotReplacedByAnotherWithTheSameName() {
        val other = Server("b", saved.name, "https://example.invalid", "y".repeat(43))
        val choices = Configuration(listOf(saved, other)).widgetChoices { emptyList() }
        val remaining = Configuration(listOf(other)).widgetChoices { emptyList() }
        assertFalse(choices.first() in remaining)
        assertTrue(choices.last() in remaining)
    }

    @Test fun testDataIsMarkedInStatusAndRealStatusesRemainIntact() {
        assertEquals("●  Тестовые данные", widgetStatus(true, Status.OK))
        for (status in Status.entries) assertEquals("●  ${status.label}", widgetStatus(false, status))
        assertEquals("Нажмите для настройки", widgetStatus(true, null))
        assertEquals("Нажмите для настройки", widgetStatus(false, null))
    }
}
