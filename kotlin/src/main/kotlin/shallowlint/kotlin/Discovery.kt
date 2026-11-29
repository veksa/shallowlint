package shallowlint.kotlin

import java.nio.file.FileVisitResult
import java.nio.file.Files
import java.nio.file.Path
import java.nio.file.SimpleFileVisitor
import java.nio.file.attribute.BasicFileAttributes
import kotlin.io.path.exists
import kotlin.io.path.isDirectory
import kotlin.io.path.name
import kotlin.io.path.readText

// Source roots are found the way Gradle lays them out by convention, without running the project's Gradle: every
// `src/<set>/kotlin` and `src/<set>/java` of a project folder and of the projects its settings include.

/** Folders that never hold sources of the project: outputs, caches, other tools' trees. */
private val SKIPPED = setOf("build", "node_modules", ".gradle", ".git", "Pods", ".idea", "out", "buildSrc")

/** Source sets of tests: the rules leave tests out, and reading them costs as much memory as the code itself. */
private fun isTestSet(set: String?): Boolean =
    set != null && (set.startsWith("test") || set.startsWith("androidTest") || set.endsWith("Test") || set.endsWith("Tests"))

val MARKERS = listOf("build.gradle.kts", "build.gradle", "settings.gradle.kts", "settings.gradle")

class SourceRoots(
    /** Folders of sources, Kotlin and Java, that the compiler reads. */
    val roots: List<Path>,
    /** Kotlin files outside any conventional root, in projects that have none. */
    val files: List<Path>,
)

fun findSourceRoots(projects: List<Path>, tests: Boolean): SourceRoots {
    val dirs = LinkedHashSet<Path>()
    for (project in projects) {
        dirs.add(project)
        for (included in settingsIncludes(project)) {
            val dir = project.resolve(included).normalize()
            if (dir.isDirectory()) dirs.add(dir)
        }
    }
    val roots = sortedSetOf<Path>()
    val files = ArrayList<Path>()
    for (dir in dirs) {
        val found = conventionalRoots(dir, tests)
        roots.addAll(found)
        if (found.isEmpty() && dir in projects) files.addAll(kotlinFiles(dir))
    }
    // A root inside another root is read once.
    val kept = roots.filter { root -> roots.none { it != root && root.startsWith(it) } }
    return SourceRoots(kept, files.sorted())
}

/**
 * The project paths a settings file includes, as folders relative to it: `include(":app", ":core:net")` gives `app` and
 * `core/net`.
 */
fun settingsIncludes(dir: Path): List<String> {
    val file = listOf("settings.gradle.kts", "settings.gradle").map { dir.resolve(it) }.firstOrNull { it.exists() }
        ?: return emptyList()
    val text = file.readText().lines().filterNot { it.trimStart().startsWith("//") }.joinToString("\n")
    val include = Regex("""\binclude\s*\(?\s*((?:["'][^"']+["']\s*,?\s*)+)\)?""")
    return include.findAll(text)
        .flatMap { match -> Regex("""["']([^"']+)["']""").findAll(match.groupValues[1]).map { it.groupValues[1] } }
        .map { it.trim(':').replace(':', '/') }
        .filter { it.isNotEmpty() }
        .distinct()
        .toList()
}

private fun walk(dir: Path, enter: (Path) -> FileVisitResult, file: (Path) -> Unit = {}) {
    if (!dir.isDirectory()) return
    Files.walkFileTree(dir, object : SimpleFileVisitor<Path>() {
        override fun preVisitDirectory(d: Path, attrs: BasicFileAttributes): FileVisitResult {
            if (d != dir && (d.name in SKIPPED || d.name.startsWith("."))) return FileVisitResult.SKIP_SUBTREE
            return enter(d)
        }

        override fun visitFile(f: Path, attrs: BasicFileAttributes): FileVisitResult {
            file(f)
            return FileVisitResult.CONTINUE
        }

        override fun visitFileFailed(f: Path, exc: java.io.IOException): FileVisitResult = FileVisitResult.CONTINUE
    })
}

/** `src/<set>/kotlin|java` below a project folder, not crossing into the folder of another project. */
private fun conventionalRoots(project: Path, tests: Boolean): List<Path> {
    val result = ArrayList<Path>()
    walk(project, { dir ->
        val set = dir.parent?.name
        when {
            dir != project && MARKERS.any { dir.resolve(it).exists() } -> FileVisitResult.SKIP_SUBTREE
            (dir.name == "kotlin" || dir.name == "java") && dir.parent?.parent?.name == "src" -> {
                if (tests || !isTestSet(set)) result.add(dir)
                FileVisitResult.SKIP_SUBTREE
            }
            else -> FileVisitResult.CONTINUE
        }
    })
    return result
}

private fun kotlinFiles(project: Path): List<Path> {
    val result = ArrayList<Path>()
    walk(project, { dir ->
        if (dir != project && MARKERS.any { dir.resolve(it).exists() }) FileVisitResult.SKIP_SUBTREE else FileVisitResult.CONTINUE
    }) { file -> if (file.name.endsWith(".kt")) result.add(file) }
    return result
}
