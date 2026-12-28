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
import org.jetbrains.kotlin.fir.FirElement
import org.jetbrains.kotlin.fir.declarations.FirAnonymousInitializer
import org.jetbrains.kotlin.fir.declarations.FirControlFlowGraphOwner
import org.jetbrains.kotlin.fir.declarations.FirFile
import org.jetbrains.kotlin.fir.declarations.FirFunction
import org.jetbrains.kotlin.fir.declarations.FirResolvePhase
import org.jetbrains.kotlin.fir.expressions.impl.FirEmptyExpressionBlock
import org.jetbrains.kotlin.fir.resolve.ScopeSession
import org.jetbrains.kotlin.fir.resolve.transformers.FirGlobalResolveProcessor
import org.jetbrains.kotlin.fir.resolve.transformers.FirTransformerBasedResolveProcessor
import org.jetbrains.kotlin.fir.resolve.transformers.createAllCompilerResolveProcessors
import org.jetbrains.kotlin.fir.session.environment.AbstractProjectFileSearchScope
import org.jetbrains.kotlin.fir.visitors.FirVisitorVoid
import org.jetbrains.kotlin.name.Name
import org.jetbrains.kotlin.platform.jvm.JvmPlatforms
import org.jetbrains.kotlin.util.PerformanceManager
import java.io.File
import java.nio.file.Path
import java.util.IdentityHashMap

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
 *
 * Function bodies are resolved one file at a time and dropped after it. The compiler keeps them all, each with its
 * control-flow graph, for the checkers and the code generation that follow: on a large repository that is more than
 * everything else it holds. `declared` gets every file, by path, once its declarations are resolved and before any
 * body is; `resolved` then gets each file in the same order with its bodies resolved, and is the only one to see them.
 */
fun resolve(
    sources: SourceRoots, classpath: List<String>, messages: Messages, disposable: Disposable,
    declared: (List<FirFile>) -> Unit, resolved: (FirFile) -> Unit,
) {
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
    if (files.isEmpty()) return declared(emptyList())
    val sourceScope = AbstractProjectFileSearchScope.EMPTY.plus(environment.getSearchScopeForProjectJavaSources())
    val (librariesScope, incremental) = prepareIncrementalCompilationContextAndLibrariesScope(configuration, environment, sourceScope)
    val libraries = JvmFrontendPipelinePhase.createLibraryListForJvm("main", configuration, emptyList())
    val sessions = JvmFrontendPipelinePhase.prepareJvmSessions(
        files, Name.special("<main>"), configuration, environment, librariesScope, libraries,
        Pipeline.isCommonSource(grouped), { false }, Pipeline.fileBelongsToModule(grouped), incremental,
    )
    val reporter = configuration.diagnosticsCollector
    val bodies = IdentityHashMap<FirFile, FirTransformerBasedResolveProcessor>()
    for (part in sessions) {
        val fir = Pipeline.buildFir(part.session, part.files, reporter)
        for (processor in createAllCompilerResolveProcessors(part.session, ScopeSession())) {
            if (processor.phase == FirResolvePhase.BODY_RESOLVE) {
                fir.forEach { bodies[it] = processor as FirTransformerBasedResolveProcessor }
                continue
            }
            processor.beforePhase()
            when (processor) {
                is FirTransformerBasedResolveProcessor -> fir.forEach(processor::processFile)
                is FirGlobalResolveProcessor -> processor.process(fir)
            }
            processor.afterPhase()
        }
    }
    val ordered = bodies.keys.sortedBy { it.sourceFile?.path ?: "" }
    declared(ordered)
    for (file in ordered) {
        val processor = bodies.getValue(file)
        processor.beforePhase()
        processor.processFile(file)
        processor.afterPhase()
        resolved(file)
        file.accept(DropBodies)
    }
}

/** Empties the function bodies of a file and drops its control-flow graphs, which hold the bodies too. */
private object DropBodies : FirVisitorVoid() {
    override fun visitElement(element: FirElement) {
        if (element is FirControlFlowGraphOwner) element.replaceControlFlowGraphReference(null)
        when (element) {
            // An empty body, not none: a function without a body reads as an abstract one.
            is FirFunction -> if (element.body != null) element.replaceBody(FirEmptyExpressionBlock())
            is FirAnonymousInitializer -> if (element.body != null) element.replaceBody(FirEmptyExpressionBlock())
        }
        element.acceptChildren(this)
    }
}
