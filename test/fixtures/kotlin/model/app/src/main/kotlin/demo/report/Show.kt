package demo.report

import demo.queue.RunQueue

fun show(q: RunQueue): String = q.items.joinToString() + q.limit + RunQueue.DEFAULT

// `banner` is in both src/debug and src/release: an ambiguous call that uses each.
fun title(name: String): String = demo.banner(name) ?: name
