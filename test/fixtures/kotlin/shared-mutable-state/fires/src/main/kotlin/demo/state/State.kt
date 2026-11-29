package demo.state

// Globals the rest of the code changes and reads behind each other's backs.
var counter = 0
val hooks = mutableMapOf<String, () -> Unit>()
const val LIMIT = 3

fun bump() {
    counter++
}

object Registry {
    var active: String? = null
    val seen = mutableListOf<String>()
}

class Box {
    companion object {
        var shared = 0
    }
}
