package demo.queue

class RunQueue(val limit: Int) {
    var items: MutableList<Int> = mutableListOf()
    private var size = 0

    fun push(x: Int) {
        if (size < limit) items.add(x)
        size++
    }

    companion object {
        const val DEFAULT = 8
        fun empty() = RunQueue(DEFAULT)
    }
}

data class Job(val id: String, var state: String)
