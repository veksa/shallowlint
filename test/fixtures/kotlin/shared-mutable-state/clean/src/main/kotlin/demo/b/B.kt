package demo.b

import demo.state.Patterns
import demo.state.count
import demo.state.started

fun b(text: String): Int = Patterns.MENTION.findAll(text).count() + count() + started.toInt() + text.replace("a", "b").length
