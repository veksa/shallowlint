package demo.greet

internal class PoliteGreeter : Greeter {
    override fun greet(name: String): String = "Good day, $name"
}

fun politeGreeter(): Greeter = PoliteGreeter()
