package demo.tools

fun parse(text: String) = text.trim()
fun format(value: Int) = value.toString()
fun load(name: String) = name.length
fun save(name: String) = name.isNotEmpty()

// Data shapes and enums are what the caller passes in and gets back: knowing them is knowing the data.
data class Request(val name: String)
data class Reply(val size: Int)
class Options(val verbose: Boolean)
enum class Level { LOW, HIGH }
enum class Mode { READ, WRITE }
