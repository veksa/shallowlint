package demo.disk

import java.io.File

/** Keeps one file per entry. */
class Shelf(private val folder: File) {
    fun readEntry(key: String): String? {
        val file = File(folder, "$key.txt")
        if (!file.exists() || file.length() == 0L) {
            return null
        }
        return file.readText()
    }

    fun writeEntry(key: String, value: String) {
        folder.mkdirs()
        File(folder, "$key.txt").writeText(value)
        println("disk shelf: wrote " + key + " in " + folder.path)
    }

    fun listEntries(prefix: String): List<String> {
        val names = folder.listFiles()?.map { it.name } ?: emptyList()
        return names.filter { it.endsWith(".txt") }.map { it.removeSuffix(".txt") }.filter { it.startsWith(prefix) }.sorted()
    }

    fun dropEntry(key: String): Boolean {
        if (readEntry(key) == null) {
            return false
        }
        return File(folder, "$key.txt").delete()
    }
}
