package demo.a

import demo.state.LIMIT
import demo.state.NAMES
import demo.state.Patterns
import demo.state.bump
import demo.state.count

fun a(text: String): String {
    bump()
    return Patterns.MENTION.replace(text, "@") + (count() + LIMIT + NAMES.size)
}
