package shallowlint.kotlin

/**
 * A small JSON writer: the model is lists of flat records, and the jar carries no JSON library for it. It collects
 * text and hands it to `target` in pieces: a writer takes a lock for every character it is given alone.
 */
class Json(private val target: Appendable) {
    private val out = StringBuilder()
    private val first = ArrayList<Boolean>()

    private fun separate() {
        if (first.isEmpty()) return
        if (first.last()) first[first.size - 1] = false else out.append(',')
    }

    private fun key(name: String) {
        separate()
        string(name)
        out.append(':')
    }

    private fun string(value: String) {
        out.append('"')
        for (c in value) when (c) {
            '"' -> out.append("\\\"")
            '\\' -> out.append("\\\\")
            '\n' -> out.append("\\n")
            '\r' -> out.append("\\r")
            '\t' -> out.append("\\t")
            else -> if (c < ' ') out.append("\\u%04x".format(c.code)) else out.append(c)
        }
        out.append('"')
    }

    fun obj(name: String? = null, body: Json.() -> Unit) {
        if (name != null) key(name) else separate()
        // One record of a top-level list per line, so a golden file diffs by record.
        if (first.size == 2) out.append('\n')
        out.append('{')
        first += true
        body()
        first.removeAt(first.size - 1)
        out.append('}')
        if (first.isEmpty() || out.length > PIECE) {
            target.append(out)
            out.setLength(0)
        }
    }

    fun array(name: String, body: Json.() -> Unit) {
        key(name)
        out.append('[')
        first += true
        body()
        first.removeAt(first.size - 1)
        if (first.size == 1) out.append('\n')
        out.append(']')
    }

    fun value(text: String?) {
        separate()
        if (text == null) out.append("null") else string(text)
    }

    fun field(name: String, text: String?) {
        key(name)
        if (text == null) out.append("null") else string(text)
    }

    fun field(name: String, number: Int) {
        key(name)
        out.append(number)
    }

    fun field(name: String, flag: Boolean) {
        key(name)
        out.append(flag)
    }

    /** A raw JSON value: `[null]`, `[]`. */
    fun raw(name: String, json: String) {
        key(name)
        out.append(json)
    }

    private companion object {
        const val PIECE = 1 shl 16
    }
}
