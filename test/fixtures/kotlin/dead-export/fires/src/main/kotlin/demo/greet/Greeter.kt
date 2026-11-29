package demo.greet

interface Greeter {
    fun greet(name: String): String
}

// Only the test calls it: a test does not keep code alive.
fun whisper(name: String): String = name.lowercase()
