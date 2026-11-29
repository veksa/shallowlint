package demo.report

import demo.queue.RunQueue

fun show(q: RunQueue): String = q.items.joinToString() + q.limit + RunQueue.DEFAULT
