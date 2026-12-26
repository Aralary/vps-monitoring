package app.vpsmonitor

// This directory belongs to a single encrypted profile. Never serialize it to the Go client.
class XrayNames private constructor(private val entries: Map<String, String>) {
    val size get() = entries.size
    fun editorText() = entries.entries.joinToString("\n") { (alias, name) -> "$alias = $name" }

    fun resolve(accounts: Accounts): Accounts {
        if (entries.isEmpty()) return accounts
        val names = accounts.names.map { entries[it] ?: it }
        // A label can also equal another, as yet unmapped, alias.
        if (names.distinct().size != names.size) return accounts
        return Accounts(accounts.sampled, names, accounts.unlabeled)
    }

    companion object {
        val empty = XrayNames(emptyMap())
        val examples = XrayNames(mapOf(
            "Клён" to "maple@example.invalid",
            "Луна" to "luna@example.invalid",
            "Маяк" to "beacon@example.invalid"
        ))

        private val printable = Regex("[\\p{L}\\p{N}\\p{P}\\p{S}\\p{M} ]{1,256}")

        fun parse(text: String): XrayNames? {
            if (text.length > 64 * 1024) return null
            val entries = mutableMapOf<String, String>()
            val names = mutableSetOf<String>()
            for (line in text.lineSequence()) {
                if (line.isBlank()) continue
                // Xray permits '=' in both identifiers and aliases.
                val separator = if (" = " in line) " = " else "="
                val at = line.indexOf(separator)
                if (at < 0 || at != line.lastIndexOf(separator)) return null
                val alias = line.substring(0, at).trim()
                val name = line.substring(at + separator.length).trim()
                if (!printable.matches(alias) || !printable.matches(name) ||
                    '\uFFFD' in alias || '\uFFFD' in name || ">>>" in alias || ">>>" in name ||
                    !names.add(name) || entries.put(alias, name) != null) return null
            }
            return XrayNames(entries).takeIf { it.editorText().length <= 64 * 1024 }
        }
    }
}
