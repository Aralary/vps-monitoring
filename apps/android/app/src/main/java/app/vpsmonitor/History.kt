package app.vpsmonitor

const val HISTORY_MS = 300_000L

data class Point(val time: Long, val value: Double, val startsLine: Boolean)

// Each server has its own clock. A failed poll, a missing metric or a null value
// breaks the line, even when the next valid point arrives within a few seconds.
class History {
    private class Trace {
        val points = ArrayDeque<Point>()
        var interrupted = true
    }

    private val byServer = mutableMapOf<String, MutableMap<String, Trace>>()

    fun update(servers: List<ServerState>, end: Long) {
        byServer.keys.retainAll(servers.map { it.id }.toSet())
        servers.forEach { record(it, end) }
    }

    fun record(server: ServerState, end: Long = server.lastSample ?: 0L) {
        val traces = byServer.getOrPut(server.id) { mutableMapOf() }
        val snap = server.snapshot
        val current = snap?.metrics.orEmpty().associateBy { it.id }
        traces.entries.removeAll { (id, trace) ->
            if (id !in current) trace.interrupted = true
            while (trace.points.isNotEmpty() && trace.points.first().time < end - HISTORY_MS) {
                trace.points.removeFirst()
            }
            trace.points.isEmpty()
        }
        for (metric in current.values) {
            val trace = traces.getOrPut(metric.id) { Trace() }
            val time = metric.sampled
            val value = metric.value
            if (time == null || value == null) {
                trace.interrupted = true
                continue
            }
            val previous = trace.points.lastOrNull()
            if (previous != null && previous.time >= time) continue
            if (time < end - HISTORY_MS) continue
            val gap = previous == null || (metric.id in listOf("cpu", "ram") && time - previous.time > 12_000)
            trace.points.addLast(Point(time, value, gap || trace.interrupted))
            trace.interrupted = false
        }
    }

    fun points(server: String, id: String) = byServer[server]?.get(id)?.points?.toList().orEmpty()
}
