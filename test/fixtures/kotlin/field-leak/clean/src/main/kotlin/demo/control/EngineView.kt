package demo.control

import demo.engine.Engine

// Stands in for an Expo module definition: a Prop closure sets the view's value from the prop.
class Definition {
    fun Prop(name: String, body: (Engine, Int) -> Unit) {}
}

fun Definition.define() {
    Prop("throttle") { engine: Engine, value: Int -> engine.throttle = value }
}
