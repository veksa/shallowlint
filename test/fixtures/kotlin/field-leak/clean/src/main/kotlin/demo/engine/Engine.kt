package demo.engine

class Engine {
    private var speed = 0

    // A val is read-only: reading it from outside hands out nothing that can change behind Engine's back.
    val rated = 100

    // Written only by a view module's Prop closure: the declaration that wires a view prop.
    var throttle = 0

    fun tick(): Snapshot {
        speed++
        return Snapshot(speed)
    }

    // A nested data class is judged by itself, not by the class around it.
    data class Snapshot(var speed: Int)
}

enum class Mode { IDLE, RUN }

@Target(AnnotationTarget.CLASS)
annotation class Entity

@Entity
class Record(var label: String)
