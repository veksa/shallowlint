package shallowlint.kotlin

import org.jetbrains.kotlin.com.intellij.openapi.util.Disposer
import java.io.PrintStream
import java.nio.file.Path
import java.nio.file.Paths
import java.util.Properties
import kotlin.io.path.readLines
import kotlin.system.exitProcess

// shallowlint-kotlin: the Kotlin frontend of shallowlint. It follows shallowlint's frontend protocol: it is given
// the repository root and the folders of the Gradle projects to read, and prints one JSON model on stdout; logs go
// to stderr, and a failure is a non-zero exit.
//
//   java -jar shallowlint-kotlin.jar --root <dir> --project <dir from the root>... [--classpath-file <file>] [--tests]

private val properties = Properties().apply {
    Main::class.java.getResourceAsStream("/shallowlint-kotlin.properties")?.use { load(it) }
}
val VERSION: String = properties.getProperty("version", "0.0.0")
val COMPILER: String = properties.getProperty("compiler", "?")

private object Main

class Options(val root: Path, val projects: List<Path>, val classpath: List<String>, val tests: Boolean)

fun parse(args: Array<String>): Options {
    var root: Path? = null
    val projects = ArrayList<String>()
    val classpath = ArrayList<String>()
    var tests = false
    var i = 0
    fun next(flag: String): String = args.getOrNull(++i) ?: throw IllegalArgumentException("$flag needs a value")
    while (i < args.size) {
        when (val arg = args[i]) {
            "--root" -> root = Paths.get(next(arg)).toAbsolutePath().normalize()
            "--project" -> projects += next(arg)
            "--classpath-file" -> classpath += Paths.get(next(arg)).readLines().map { it.trim() }.filter { it.isNotEmpty() }
            "--tests" -> tests = true
            else -> throw IllegalArgumentException("unknown argument $arg")
        }
        i++
    }
    val base = root ?: throw IllegalArgumentException("--root is required")
    val dirs = (projects.ifEmpty { listOf("") }).map { base.resolve(it).normalize() }.distinct()
    return Options(base, dirs, classpath, tests)
}

fun run(options: Options, log: PrintStream = System.err): String {
    val started = System.nanoTime()
    val sources = findSourceRoots(options.projects, options.tests)
    val messages = Messages()
    val disposable = Disposer.newDisposable("shallowlint-kotlin")
    try {
        val files = resolve(sources, options.classpath, messages, disposable)
            .sortedBy { it.sourceFile?.path ?: "" }
        val builder = ModelBuilder(options.root, options.projects)
        builder.declare(files)
        builder.reference(files)
        val diagnostics = ArrayList<String>()
        if (builder.projects.all { it.files == 0 }) diagnostics += "kotlin: no Kotlin sources found in the projects' src/<set>/kotlin and src/<set>/java folders"
        val json = Json()
        builder.write(json, "shallowlint-kotlin $VERSION", "kotlin-fir $COMPILER", diagnostics)
        log.println(
            "shallowlint-kotlin: ${sources.roots.size} source roots, ${files.size} files, ${builder.items.size} items, " +
                "${builder.references.size} references, ${builder.unresolved} unresolved names, ${(System.nanoTime() - started) / 1_000_000} ms",
        )
        return json.toString()
    } finally {
        Disposer.dispose(disposable)
    }
}

fun main(args: Array<String>) {
    if (args.singleOrNull() == "--version") {
        println("shallowlint-kotlin $VERSION (kotlin-fir $COMPILER)")
        return
    }
    val options = try {
        parse(args)
    } catch (error: IllegalArgumentException) {
        System.err.println("shallowlint-kotlin: ${error.message}")
        exitProcess(2)
    }
    val output = run(options)
    System.out.write(output.toByteArray(Charsets.UTF_8))
    System.out.flush()
}
