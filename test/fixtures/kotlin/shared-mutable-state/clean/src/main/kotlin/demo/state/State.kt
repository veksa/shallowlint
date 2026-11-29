package demo.state

// State its own file keeps: others reach it only through functions.
private var counter = 0
private val seen = mutableListOf<String>()

fun bump() {
    counter++
    seen.add(counter.toString())
}

fun count(): Int = counter

// Values nothing changes once they are built.
const val LIMIT = 3
val NAMES = listOf("a", "b")
var started = System.currentTimeMillis()

object Patterns {
    // `replace` on a regex or a string returns a new string: it changes nothing.
    val MENTION = Regex("<@([A-Z0-9]+)>")
}
