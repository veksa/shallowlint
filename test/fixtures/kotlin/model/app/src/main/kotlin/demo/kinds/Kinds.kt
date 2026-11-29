package demo.kinds

annotation class Entity

typealias Name = String

enum class Level { LOW, HIGH }

interface Shape {
    val size: Int
    fun area(): Int
}

sealed class Outcome {
    data class Done(val value: Int) : Outcome()
    object Skipped : Outcome()
}

@Entity
class Account(var balance: Long)

@JvmRecord
data class Point(val x: Int, val y: Int)

object Registry {
    var count = 0
    fun register(name: Name) {
        count++
    }
}

abstract class Base(val label: String) {
    abstract fun run()
}

internal class Worker(label: String) : Base(label), Shape {
    internal var progress = 0
    override val size: Int get() = progress
    private val started: Long

    init {
        started = System.nanoTime()
    }

    override fun area() = size * size
    override fun run() {
        progress++
    }

    class Settings(var retries: Int)
}
