package app.vpsmonitor

import org.junit.Assert.*
import org.junit.Test

class HistoryTest {
    private val chart = History()
    private fun record(id: String, time: Long, extra: Long?, value: Double? = 0.0) {
        val cpu = Metric("cpu", "CPU", "%", value, "bar", time)
        val ram = cpu.copy(id = "ram")
        val item = extra?.let { Metric("extra/one", "Новый", "", value, "sparkline", it) }
        val snap = Snapshot(time, cpu, ram, "", null, null, "", null, null, null, listOfNotNull(item))
        chart.record(ServerState(id, id, Status.OK, snap))
    }

    @Test fun repeatedSamplesAndServerIsolation() {
        record("a", 10_000, 10_000)
        record("a", 15_000, 10_000)
        record("b", 15_000, 15_000, 11.0)
        assertEquals(2, chart.points("a", "cpu").size)
        assertEquals(0.0, chart.points("a", "extra/one").single().value, 0.0)
        assertEquals(11.0, chart.points("b", "extra/one").single().value, 0.0)
        record("a", 20_000, null)
        record("a", 25_000, 25_000)
        assertTrue(chart.points("a", "extra/one").last().startsLine)
        assertFalse(chart.points("a", "cpu").last().startsLine)
    }

    @Test fun errorsNullsAndAgeBreakCurves() {
        record("a", 10_000, 10_000)
        chart.record(ServerState("a", "А", Status.OFFLINE, null))
        record("a", 15_000, 15_000)
        assertTrue(chart.points("a", "cpu").last().startsLine)
        record("a", 20_000, 15_000, null)
        record("a", 25_000, 25_000)
        assertTrue(chart.points("a", "extra/one").last().startsLine)
        record("a", 330_000, 25_000)
        assertEquals(330_000L, chart.points("a", "cpu").single().time)
        assertTrue(chart.points("a", "extra/one").isEmpty())
    }

    @Test fun offlineWindowsExpireAndReplacedServersAreRemoved() {
        record("a", 10_000, 10_000)
        record("b", 10_000, 10_000)
        val unavailable = ServerState("a", "А", Status.OFFLINE, null, 10_000L)
        chart.update(listOf(unavailable), 15_000)
        assertTrue(chart.points("b", "cpu").isEmpty())
        assertEquals(1, chart.points("a", "extra/one").size)
        chart.update(listOf(unavailable), 10_001 + HISTORY_MS)
        assertTrue(chart.points("a", "cpu").isEmpty())
        assertTrue(chart.points("a", "extra/one").isEmpty())
    }
}
