package shallowlint.kotlin

import org.jetbrains.kotlin.cli.common.GroupedKtSources
import org.jetbrains.kotlin.cli.common.allFiles
import org.jetbrains.kotlin.cli.common.arguments.K2JVMCompilerArguments
import org.jetbrains.kotlin.cli.common.collectSources
import org.jetbrains.kotlin.cli.common.diagnosticsCollector
import org.jetbrains.kotlin.cli.common.messages.CompilerMessageSeverity
import org.jetbrains.kotlin.cli.common.messages.CompilerMessageSourceLocation
import org.jetbrains.kotlin.cli.common.messages.GroupingMessageCollector
import org.jetbrains.kotlin.cli.common.messages.MessageCollector
import org.jetbrains.kotlin.cli.jvm.compiler.EnvironmentConfigFiles
import org.jetbrains.kotlin.cli.jvm.compiler.prepareIncrementalCompilationContextAndLibrariesScope
import org.jetbrains.kotlin.cli.pipeline.ArgumentsPipelineArtifact
import org.jetbrains.kotlin.cli.pipeline.jvm.JvmConfigurationPipelinePhase
import org.jetbrains.kotlin.cli.pipeline.jvm.JvmFrontendPipelinePhase
import org.jetbrains.kotlin.com.intellij.openapi.Disposable
import org.jetbrains.kotlin.config.Services
import org.jetbrains.kotlin.fir.declarations.FirFile
import org.jetbrains.kotlin.fir.session.environment.AbstractProjectFileSearchScope
import org.jetbrains.kotlin.name.Name
import org.jetbrains.kotlin.platform.jvm.JvmPlatforms
import org.jetbrains.kotlin.util.PerformanceManager
import java.io.File
import java.nio.file.Path

/** Messages of the compiler: only counted, since with no classpath most of them are references to libraries. */
class Messages : MessageCollector {
    var errors = 0
    val first = ArrayList<String>()

    override fun clear() {}
    override fun hasErrors() = errors > 0
    override fun report(severity: CompilerMessageSeverity, message: String, location: CompilerMessageSourceLocation?) {
        if (!severity.isError) return
        errors++
        if (first.size < 5) first += "${location?.path ?: "-"}:${location?.line ?: 0}: $message".take(300)
    }
}

/**
 * Reads the sources with the K2 frontend and resolves them, without the checkers that only report diagnostics and
 * without code generation: the model needs what each name refers to, not whether the code compiles.
 */
fun resolve(sources: SourceRoots, classpath: List<String>, messages: Messages, disposable: Disposable): List<FirFile> {
    val stdlib = File(Unit::class.java.protectionDomain.codeSource.location.toURI()).path
    val arguments = K2JVMCompilerArguments().apply {
        freeArgs = (sources.roots + sources.files).map(Path::toString)
        this.classpath = (listOf(stdlib) + classpath).joinToString(File.pathSeparator)
        noStdlib = true
        noReflect = true
        jdkHome = System.getProperty("java.home")
        jvmTarget = "17"
        moduleName = "main"
        suppressWarnings = true
        skipPrereleaseCheck = true
        skipMetadataVersionCheck = true
        allowNoSourceFiles = true
        reportPerf = false
    }
    val performance = object : PerformanceManager(JvmPlatforms.defaultJvmPlatform, "shallowlint-kotlin") {}
    val artifact = ArgumentsPipelineArtifact(arguments, Services.EMPTY, disposable, GroupingMessageCollector(messages, false, false), performance)
    val configuration = JvmConfigurationPipelinePhase.executePhase(artifact)?.configuration
        ?: error("the compiler refused its configuration: ${messages.first.joinToString("; ")}")

    val environment = JvmFrontendPipelinePhase.createProjectEnvironment(configuration, disposable, EnvironmentConfigFiles.JVM_CONFIG_FILES)
    val grouped: GroupedKtSources = collectSources(configuration, environment)
    val files = grouped.allFiles
    if (files.isEmpty()) return emptyList()
    val sourceScope = AbstractProjectFileSearchScope.EMPTY.plus(environment.getSearchScopeForProjectJavaSources())
    val (librariesScope, incremental) = prepareIncrementalCompilationContextAndLibrariesScope(configuration, environment, sourceScope)
    val libraries = JvmFrontendPipelinePhase.createLibraryListForJvm("main", configuration, emptyList())
    val sessions = JvmFrontendPipelinePhase.prepareJvmSessions(
        files, Name.special("<main>"), configuration, environment, librariesScope, libraries,
        Pipeline.isCommonSource(grouped), { false }, Pipeline.fileBelongsToModule(grouped), incremental,
    )
    val reporter = configuration.diagnosticsCollector
    val result = ArrayList<FirFile>()
    for (part in sessions) {
        val fir = Pipeline.buildFir(part.session, part.files, reporter)
        result += Pipeline.resolve(part.session, fir)
    }
    return result
}
