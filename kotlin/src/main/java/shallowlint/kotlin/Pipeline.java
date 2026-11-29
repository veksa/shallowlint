package shallowlint.kotlin;

import java.util.List;
import kotlin.jvm.functions.Function1;
import kotlin.jvm.functions.Function2;
import org.jetbrains.kotlin.KtSourceFile;
import org.jetbrains.kotlin.cli.common.FirSessionConstructionUtilsKt;
import org.jetbrains.kotlin.cli.common.GroupedKtSources;
import org.jetbrains.kotlin.diagnostics.DiagnosticReporter;
import org.jetbrains.kotlin.fir.FirSession;
import org.jetbrains.kotlin.fir.declarations.FirFile;
import org.jetbrains.kotlin.fir.pipeline.AnalyseKt;
import org.jetbrains.kotlin.fir.pipeline.FirUtilsKt;

/**
 * The steps of the compiler's JVM frontend that its Kotlin declarations do not offer to Kotlin callers: they are
 * public in the bytecode, and called from Java.
 */
final class Pipeline {
    private Pipeline() {
    }

    static Function1<KtSourceFile, Boolean> isCommonSource(GroupedKtSources sources) {
        return FirSessionConstructionUtilsKt.isCommonSourceForLt(sources);
    }

    static Function2<KtSourceFile, String, Boolean> fileBelongsToModule(GroupedKtSources sources) {
        return FirSessionConstructionUtilsKt.getFileBelongsToModuleForLt(sources);
    }

    static List<FirFile> buildFir(FirSession session, List<KtSourceFile> files, DiagnosticReporter reporter) {
        return FirUtilsKt.buildFirViaLightTree(session, files, reporter, null);
    }

    static List<FirFile> resolve(FirSession session, List<FirFile> files) {
        return AnalyseKt.runResolution(session, files).getSecond();
    }
}
