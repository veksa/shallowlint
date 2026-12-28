package demo.greet

fun initials(names: Array<*>): String = names.joinToString("") { it.toString().take(1) }
