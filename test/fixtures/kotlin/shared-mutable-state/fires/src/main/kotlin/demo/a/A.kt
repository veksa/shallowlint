package demo.a

import demo.state.Box
import demo.state.Registry
import demo.state.counter
import demo.state.hooks

fun a(): Int {
    hooks["x"] = {}
    Registry.active = "a"
    Registry.seen.add("a")
    Box.shared += 1
    return counter
}
