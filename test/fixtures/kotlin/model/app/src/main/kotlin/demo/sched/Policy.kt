package demo.sched

import demo.kinds.Level
import demo.queue.Job
import demo.queue.RunQueue

fun drain(q: RunQueue, job: Job) {
    if (q.items.isNotEmpty()) q.items = mutableListOf()
    q.items.add(1)
    job.state = "done"
    val local = Job("a", "b")
    local.state = "x"
    q.push(3)
    listOf(1).forEach(q::push)
}

val defaultLevel = Level.LOW
