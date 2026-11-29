package demo.engine

class Engine {
    private var speed = 0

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
