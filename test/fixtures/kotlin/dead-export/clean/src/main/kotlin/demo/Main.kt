package demo

import demo.greet.Greeter
import demo.greet.initials
import demo.greet.politeGreeter
import org.webrtc.VideoDecoderFactory

// The entry: `main` starts the program.
fun main() {
    val greeter: Greeter = politeGreeter()
    println(greeter.greet("world"))
    report(factory())
}

// The type of `?.let`'s value comes from a library off the classpath: the bare names are still these functions.
fun report(factory: VideoDecoderFactory) {
    println(factory.supportedCodecs?.let(::initials))
    println(factory.supportedCodecs?.let(::codecCount))
}

private fun factory(): VideoDecoderFactory = TODO()
