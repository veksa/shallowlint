package demo.b

import demo.state.Box
import demo.state.LIMIT
import demo.state.Registry
import demo.state.counter
import demo.state.hooks

fun b(): Int = counter + hooks.size + LIMIT + (Registry.active?.length ?: 0) + Registry.seen.size + Box.shared
