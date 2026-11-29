package demo.tools

fun parse(text: String) = text.trim()
fun format(value: Int) = value.toString()
fun load(name: String) = name.length
fun save(name: String) = name.isNotEmpty()
fun open(name: String) = name.uppercase()
fun close(name: String) = name.lowercase()
fun lock(name: String) = name.reversed()
fun unlock(name: String) = name.first()
