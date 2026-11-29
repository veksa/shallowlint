package demo.engine

class Engine {
    var speed = 0
    internal var load = 0
    private var ticks = 0

    fun tick() {
        ticks++
        speed++
    }

    // A nested class is an owner of its own: its state leaks even though Engine's other fields stay inside.
    class Gauge(var level: Int) {
        fun bump() {
            level++
        }
    }
}

// An init block is constructor logic: Meter guards its value, so it is not a data shape.
class Meter(var value: Int) {
    init {
        require(value >= 0)
    }
}
