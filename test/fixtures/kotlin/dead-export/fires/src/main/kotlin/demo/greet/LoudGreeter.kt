package demo.greet

// Nothing names it, but it implements a live interface: something finds it by that interface.
class LoudGreeter : Greeter {
    override fun greet(name: String): String = "HELLO, $name"
}
