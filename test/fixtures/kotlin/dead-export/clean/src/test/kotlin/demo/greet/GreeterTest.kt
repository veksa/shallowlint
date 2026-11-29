package demo.greet

class GreeterTest {
    fun greetsPolitely() {
        check(politeGreeter().greet("Ann") == "Good day, Ann")
    }
}
