package app.vpsmonitor

import org.junit.Assert.*
import org.junit.Test

class MetricsTest {
    private val sample = "2026-01-01T10:00:00Z"

    @Test fun widgetNeverFallsBackToAnotherServer() {
        val first = ServerState("a", "Одинаково", Status.OFFLINE, null)
        val second = ServerState("b", "Одинаково", Status.AUTH, null)
        assertSame(first, Dashboard(false, listOf(second, first)).server("a"))
        assertNull(Dashboard(false, listOf(second)).server("a"))
        assertNull(Dashboard(false, listOf(first, second)).server(null))
        assertNull(Dashboard(false, listOf(first, first)).server("a"))
    }

    @Test fun ageUsesLastGoodSampleAndNeverShowsNegativeDelay() {
        assertEquals("", age(null, 0))
        assertEquals("сейчас", age(5000, 0))
        assertEquals("15 с назад", age(1000, 16_000))
        assertEquals("15 мин назад", age(0, 900_000))
        assertEquals("1 ч назад", age(0, 3_600_000))
        assertEquals("1 дн. назад", age(0, 86_400_000))
    }

    @Test fun nullZeroRatesAndDynamicMetrics() {
        val raw = """[{"id":"a","name":"А","status":"ok","metrics":{
            "sampled_at":"$sample","cpu_percent":null,
            "memory":{"used_percent":0,"used_bytes":0,"total_bytes":1073741824},
            "network":{"rx_bytes_per_sec":2300000,"tx_bytes_per_sec":0,"state":"up"},
            "xray":{"online_accounts":null,"established_tcp":0},
            "extra_metrics":[
              {"id":"disk","label":"Диск","value":0,"unit":"%","view":"bar","sampled_at":"$sample"},
              {"id":"disk","label":"Дубликат","value":null,"unit":"%"},
              {"id":"bad","label":"Ошибка","value":"1","unit":"%"},
              {"id":"fan","label":"Вентилятор","value":null,"unit":"об/м","view":"sparkline"},
              {"id":"other","label":"Другое","value":9,"unit":"с","view":"custom","sampled_at":"$sample"}
            ]}}]"""
        val snap = parseServers(raw).single().snapshot!!
        assertEquals("—", snap.cpu.display)
        assertEquals("0 %", snap.ram.display)
        assertEquals("0 из 1 ГиБ", snap.memory)
        assertEquals("18,4", number(snap.rx))
        assertEquals("0", number(snap.tx))
        assertNull(snap.accounts)
        assertEquals(0, snap.tcp)
        assertEquals(listOf("extra/disk", "extra/fan", "extra/other"), snap.extra.map { it.id })
        assertTrue(snap.extra.first().bar)
        assertEquals("—", snap.extra[1].display)
        assertEquals("9 с", snap.extra[2].display)
    }

    @Test fun failedServersCannotReturnOldMetrics() {
        for (status in Status.entries.filter { it != Status.OK }) {
            val row = parseServers("""[{"id":"a","name":"А","status":"${status.name.lowercase()}",
                "metrics":{"sampled_at":"$sample","cpu_percent":1}}]""").single()
            assertEquals(status, row.status)
            assertNull(row.snapshot)
        }
        val invalid = parseServers("""[{"id":"a","name":"А","status":"ok","metrics":{}}]""").single()
        assertEquals(Status.INVALID, invalid.status)
    }

    @Test fun accountCountsRequireMatchingServerAndPermission() {
        val raw = """{"id":"a","name":"А","status":"ok","online":{
            "accounts_sampled_at":"$sample","aliases":["Луна"],"unlabeled_count":2,"online_accounts":3}}"""
        val accounts = parseAccounts(raw, "a").second!!
        assertEquals(2, accounts.unlabeled)
        assertEquals(listOf("Луна"), accounts.names)
        assertNull(parseAccounts(raw, "b").second)
        assertNull(parseAccounts(raw.replace(":3}", ":1}"), "a").second)
        assertEquals(Status.FORBIDDEN to null, parseAccounts(raw.replace("ok", "forbidden"), "a"))
    }

    @Test fun listVisibilityAndLateReplies() {
        val session = OnlineSession()
        assertNull(session.next("a", 9L))
        session.show()
        val first = session.next("a", 9L)!!
        assertNull(session.next("a", 9L))
        val next = session.next("a", 10L)!!
        assertFalse(session.current(first))
        session.close()
        assertFalse(session.current(next))
        session.show()
        val reopened = session.next("a", 10L)!!
        assertFalse(session.current(next))
        val other = session.next("b", 10L)!!
        assertFalse(session.current(reopened))
        assertTrue(session.current(other))
        session.next("b", null)
        assertFalse(session.current(other))
    }
}
