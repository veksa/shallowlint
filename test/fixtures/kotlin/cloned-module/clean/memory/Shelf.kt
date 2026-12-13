package demo.memory

/** Keeps entries in a map, up to a limit. */
class Shelf(private val limit: Int) {
    private val entries = LinkedHashMap<String, String>()

    fun readEntry(key: String): String? {
        val value = entries.remove(key) ?: return null
        entries[key] = value
        return value
    }

    fun writeEntry(key: String, value: String) {
        entries.remove(key)
        entries[key] = value
        while (entries.size > limit) {
            entries.remove(entries.keys.first())
        }
    }

    fun listEntries(prefix: String): List<String> {
        val keys = ArrayList<String>()
        for (key in entries.keys) {
            if (key.startsWith(prefix)) {
                keys.add(key)
            }
        }
        return keys
    }

    fun dropEntry(key: String): Boolean {
        val dropped = entries.remove(key) != null
        if (dropped && entries.isEmpty()) {
            println("memory shelf: empty after dropping " + key)
        }
        return dropped
    }
}
