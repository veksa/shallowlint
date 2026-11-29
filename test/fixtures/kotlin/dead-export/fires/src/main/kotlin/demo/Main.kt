package demo

import demo.greet.Greeter
import demo.greet.politeGreeter

// The entry: `main` starts the program.
fun main() {
    val greeter: Greeter = politeGreeter()
    println(greeter.greet("world"))
}
