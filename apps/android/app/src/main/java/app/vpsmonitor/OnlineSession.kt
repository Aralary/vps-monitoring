package app.vpsmonitor

// Match the maximum age of the Go client's private response, including UI queue delays.
internal fun onlineRemaining(sampled: Long, now: Long): Long =
    30_000L - (now - sampled).coerceIn(0L, 30_000L)

// Each request gets a distinct object, including close/reopen on the same sample.
// No aliases or response body are retained here.
class OnlineSession {
    class Ticket(val server: String, val sampled: Long)

    @Volatile private var ticket: Ticket? = null
    var open = false
        private set

    fun show() { open = true }

    fun close() {
        open = false
        ticket = null
    }

    fun next(server: String, sampled: Long?): Ticket? {
        if (!open || sampled == null) {
            ticket = null
            return null
        }
        if (ticket?.let { it.server == server && it.sampled == sampled } == true) return null
        return Ticket(server, sampled).also { ticket = it }
    }

    fun current(request: Ticket) = request === ticket
}
