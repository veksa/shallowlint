package shallowlint.kotlin

import java.io.PrintStream
import java.io.OutputStream
import java.nio.file.Files
import java.nio.file.Path
import java.nio.file.Paths
import kotlin.io.path.exists
import kotlin.io.path.isDirectory
import kotlin.io.path.name
import kotlin.io.path.readText
import kotlin.io.path.writeText
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue
import kotlin.test.fail

/**
 * Golden models: each case under test/fixtures/kotlin — a folder with a Gradle settings or build file — is read and its
 * model compared with `<case>.golden.json` beside it. The Go rule tests read the same files. To record them again:
 * `./gradlew test -Dshallowlint.update=1`.
 */
class GoldenTest {
    private val fixtures: Path = Paths.get(System.getProperty("shallowlint.fixtures") ?: error("shallowlint.fixtures is not set"))
    private val update = System.getProperty("shallowlint.update").orEmpty().isNotEmpty()
    private val quiet = PrintStream(OutputStream.nullOutputStream())
    private val version = Regex("\"frontend\":\"shallowlint-kotlin [^\"]*\"")

    private fun model(options: Options) = StringBuilder().also { run(options, it, quiet) }.toString()

    private fun hasMarker(dir: Path) = MARKERS.any { dir.resolve(it).exists() }

    private fun cases(): List<Path> = Files.walk(fixtures).use { paths ->
        paths.filter { it.isDirectory() && hasMarker(it) && !hasMarker(it.parent) }.sorted().toList()
    }

    /** The projects of a case, as shallowlint finds them: folders with a build file. */
    private fun projects(case: Path): List<String> = Files.walk(case).use { paths ->
        paths.filter { it.isDirectory() && (it.resolve("build.gradle.kts").exists() || it.resolve("build.gradle").exists()) }
            .map { case.relativize(it).toString() }.sorted().toList()
    }

    @Test
    fun modelsMatchTheGoldenFiles() {
        val cases = cases()
        assertTrue(cases.size >= 7, "found ${cases.size} cases under $fixtures")
        val failed = ArrayList<String>()
        for (case in cases) {
            // A rule's case is read as shallowlint reads a repository, with its tests; `model` without them.
            val tests = if (fixtures.relativize(case).startsWith("model")) emptyList() else listOf("--tests")
            val args = listOf("--root", case.toString()) + projects(case).flatMap { listOf("--project", it) } + tests
            // The frontend's version is written as 0.0.0: a release bumps the version, not the goldens.
            val output = model(parse(args.toTypedArray())).replaceFirst(version, "\"frontend\":\"shallowlint-kotlin 0.0.0\"")
            val golden = case.resolveSibling("${case.name}.golden.json")
            if (update) {
                golden.writeText(output + "\n")
                continue
            }
            if (!golden.exists()) fail("no golden file $golden")
            if (golden.readText() != output + "\n") failed += fixtures.relativize(case).toString()
        }
        assertEquals(emptyList(), failed, "models differ from the golden files; record with -Dshallowlint.update=1 and review the diff")
    }

    @Test
    fun testSourceSetsAreLeftOut() {
        val case = fixtures.resolve("model")
        val output = model(parse(arrayOf("--root", case.toString(), "--project", "app")))
        assertTrue("WorkerTest" !in output)
        val withTests = model(parse(arrayOf("--root", case.toString(), "--project", "app", "--tests")))
        assertTrue("WorkerTest" in withTests)
    }

    @Test
    fun settingsIncludesBecomeFolders() {
        val dir = Files.createTempDirectory("shallowlint-kotlin-settings")
        try {
            val file = dir.resolve("settings.gradle.kts")
            file.writeText("include(\":app\")\ninclude(\":core:net\", \":core:db\")\n// include(\":old\")\n")
            assertEquals(listOf("app", "core/net", "core/db"), settingsIncludes(dir))
            Files.delete(file)
        } finally {
            Files.delete(dir)
        }
    }
}
