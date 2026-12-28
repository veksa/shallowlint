package shallowlint.kotlin

import org.jetbrains.kotlin.KtFakeSourceElementKind
import org.jetbrains.kotlin.KtSourceElement
import org.jetbrains.kotlin.com.intellij.lang.LighterASTNode
import org.jetbrains.kotlin.com.intellij.openapi.util.Ref
import org.jetbrains.kotlin.descriptors.ClassKind
import org.jetbrains.kotlin.descriptors.Modality
import org.jetbrains.kotlin.descriptors.Visibilities
import org.jetbrains.kotlin.descriptors.Visibility
import org.jetbrains.kotlin.fir.FirElement
import org.jetbrains.kotlin.fir.declarations.FirAnonymousInitializer
import org.jetbrains.kotlin.fir.declarations.FirConstructor
import org.jetbrains.kotlin.fir.declarations.FirDeclaration
import org.jetbrains.kotlin.fir.declarations.FirEnumEntry
import org.jetbrains.kotlin.fir.declarations.FirFile
import org.jetbrains.kotlin.fir.declarations.FirNamedFunction
import org.jetbrains.kotlin.fir.declarations.FirProperty
import org.jetbrains.kotlin.fir.declarations.FirPropertyAccessor
import org.jetbrains.kotlin.fir.declarations.FirRegularClass
import org.jetbrains.kotlin.fir.declarations.FirTypeAlias
import org.jetbrains.kotlin.fir.expressions.FirAnnotation
import org.jetbrains.kotlin.fir.declarations.FirAnonymousFunction
import org.jetbrains.kotlin.fir.expressions.FirCallableReferenceAccess
import org.jetbrains.kotlin.fir.expressions.FirDesugaredAssignmentValueReferenceExpression
import org.jetbrains.kotlin.fir.expressions.FirExpression
import org.jetbrains.kotlin.fir.expressions.FirFunctionCall
import org.jetbrains.kotlin.fir.expressions.FirImplicitInvokeCall
import org.jetbrains.kotlin.fir.expressions.FirLiteralExpression
import org.jetbrains.kotlin.fir.expressions.FirQualifiedAccessExpression
import org.jetbrains.kotlin.fir.expressions.FirResolvedQualifier
import org.jetbrains.kotlin.fir.expressions.FirVariableAssignment
import org.jetbrains.kotlin.fir.references.FirErrorNamedReference
import org.jetbrains.kotlin.fir.resolve.diagnostics.ConeAmbiguityError
import org.jetbrains.kotlin.fir.references.FirNamedReference
import org.jetbrains.kotlin.fir.references.FirReference
import org.jetbrains.kotlin.fir.references.FirResolvedNamedReference
import org.jetbrains.kotlin.fir.symbols.FirBasedSymbol
import org.jetbrains.kotlin.fir.symbols.impl.FirBackingFieldSymbol
import org.jetbrains.kotlin.fir.symbols.impl.FirCallableSymbol
import org.jetbrains.kotlin.fir.symbols.impl.FirClassLikeSymbol
import org.jetbrains.kotlin.fir.symbols.impl.FirConstructorSymbol
import org.jetbrains.kotlin.fir.symbols.impl.FirPropertySymbol
import org.jetbrains.kotlin.fir.symbols.impl.FirValueParameterSymbol
import org.jetbrains.kotlin.fir.types.ConeClassLikeType
import org.jetbrains.kotlin.fir.types.ConeErrorType
import org.jetbrains.kotlin.fir.types.FirErrorTypeRef
import org.jetbrains.kotlin.fir.types.FirUserTypeRef
import org.jetbrains.kotlin.fir.types.ConeKotlinType
import org.jetbrains.kotlin.fir.types.ConeKotlinTypeProjection
import org.jetbrains.kotlin.fir.types.FirResolvedTypeRef
import org.jetbrains.kotlin.fir.types.abbreviatedType
import org.jetbrains.kotlin.fir.types.coneType
import org.jetbrains.kotlin.fir.types.coneTypeOrNull
import org.jetbrains.kotlin.fir.types.lowerBoundIfFlexible
import org.jetbrains.kotlin.fir.unwrapFakeOverrides
import org.jetbrains.kotlin.fir.visitors.FirVisitorVoid
import org.jetbrains.kotlin.lexer.KtTokens
import org.jetbrains.kotlin.name.ClassId
import org.jetbrains.kotlin.name.FqName
import org.jetbrains.kotlin.name.Name
import java.nio.file.Path
import java.nio.file.Paths
import java.util.IdentityHashMap
import kotlin.io.path.exists
import kotlin.io.path.readText

/**
 * Annotations that make a class a description of stored or transferred data: JPA entities and their parts,
 * serialization, configuration bound from properties, records.
 */
val DATA_ANNOTATIONS = setOf(
    "Entity", "Table", "Embeddable", "MappedSuperclass", "Serializable", "ConfigurationProperties", "JvmRecord",
)

/** Calls on a receiver that change it: a collection, a map, an atomic, a flow or a channel. */
val MUTATORS = setOf(
    "add", "addAll", "remove", "removeAll", "removeAt", "removeIf", "retainAll", "clear", "put", "putAll", "putIfAbsent",
    "set", "getOrPut", "compute", "computeIfAbsent", "computeIfPresent", "merge", "replace", "replaceAll", "sort",
    "sortBy", "sortWith", "plusAssign", "minusAssign", "addFirst", "addLast", "removeFirst", "removeLast", "push",
    "pop", "offer", "poll", "update", "incrementAndGet", "decrementAndGet", "getAndIncrement", "getAndSet", "lazySet",
    "compareAndSet", "emit", "tryEmit", "send", "trySend",
)

/** A call into `kotlin.text`: `String.replace` and `Regex.replace` return a new string and change nothing. */
fun isTextCall(reference: FirNamedReference): Boolean =
    ((reference as? FirResolvedNamedReference)?.resolvedSymbol as? FirCallableSymbol<*>)?.callableId?.packageName?.asString() == "kotlin.text"

class Item(
    val key: String, val name: String, val kind: String, val module: String, val file: String, val line: Int,
    val column: Int, val parent: String?, val exported: Boolean, val visibility: String, val static: Boolean,
    val readonly: Boolean, val decorators: List<String>, val constructorLogic: Boolean, val constant: Boolean,
    val extends: String?, val abstract: Boolean, val dataShape: Boolean, val supertypes: List<String> = emptyList(),
    val implements: Boolean = false,
)

class Reference(
    val target: String, val from: String?, val module: String, val file: String, val line: Int, val column: Int,
    val access: String, val inFunction: Boolean, val inDecorator: Boolean, val onLocal: Boolean, val handedOver: Boolean,
)

class Edge(val from: String, val to: String, var kind: String, val specifier: String, val file: String, val line: Int)

class Project(val dir: String, val config: String) {
    var files = 0
}

class Module(val id: String, val parent: String?, val project: String) {
    val files = ArrayList<String>()
}

/** A source file of the model: its path from the root, its module and project, and its lines. */
class Source(val rel: String, val module: String, val project: Project, text: String) {
    private val lineStarts: IntArray = buildList {
        add(0)
        for (i in text.indices) if (text[i] == '\n') add(i + 1)
    }.toIntArray()

    fun position(offset: Int): Pair<Int, Int> {
        var index = lineStarts.binarySearch(offset)
        if (index < 0) index = -index - 2
        return Pair(index + 1, offset - lineStarts[index] + 1)
    }
}

/**
 * Builds the model from resolved FIR. Items are the declarations a caller can name: classes, objects, interfaces,
 * enums and their entries, type aliases, functions, properties. Modules are files and the folders above them up to
 * the Gradle project's folder. Imports are drawn from references between modules, since Kotlin code reaches
 * whatever shares its package without importing it.
 */
class ModelBuilder(private val root: Path, projectDirs: List<Path>) {
    val items = ArrayList<Item>()
    val references = ArrayList<Reference>()
    val edges = LinkedHashMap<String, Edge>()
    val modules = LinkedHashMap<String, Module>()
    val projects: List<Project>
    private val projectByDir: List<Pair<Path, Project>>
    private val keyOf = IdentityHashMap<FirBasedSymbol<*>, String>()
    private val classKey = HashMap<ClassId, String>()
    /** Top-level functions by their full name; more than one where it is overloaded. */
    private val functionKeys = HashMap<FqName, MutableList<String>>()
    private val itemByKey = HashMap<String, Item>()
    private val sources = HashMap<String, Source?>()
    private val packages = HashSet<String>()

    /** Names the frontend could not resolve: with no classpath, mostly members of library types. */
    var unresolved = 0

    /** The unresolved names as `file: name`: a member called through a library's type may be called by one of them. */
    private val unresolvedNames = sortedSetOf<String>()

    init {
        projectByDir = projectDirs.map { dir ->
            val rel = relative(dir)
            val marker = MARKERS.firstOrNull { dir.resolve(it).exists() } ?: MARKERS.first()
            dir to Project(rel, if (rel.isEmpty()) marker else "$rel/$marker")
        }.sortedByDescending { it.first.nameCount }
        projects = projectByDir.map { it.second }.sortedBy { it.config }
    }

    private fun relative(path: Path): String = root.relativize(path).toString().replace('\\', '/')

    /** The project folder a file lies in: the deepest one, when projects nest. */
    private fun projectOf(file: Path): Project? = projectByDir.firstOrNull { file.startsWith(it.first) }?.second

    private fun sourceOf(file: FirFile): Source? {
        val path = file.sourceFile?.path ?: return null
        return sources.getOrPut(path) {
            val abs = Paths.get(path).toAbsolutePath().normalize()
            if (!path.endsWith(".kt")) return@getOrPut null
            val project = projectOf(abs) ?: return@getOrPut null
            val rel = relative(abs)
            val module = rel.removeSuffix(".kt")
            project.files++
            addModule(module, project).files += rel
            Source(rel, module, project, abs.readText().replace("\r\n", "\n"))
        }
    }

    /** Adds a module and the folders above it, up to the project's folder. */
    private fun addModule(id: String, project: Project): Module {
        modules[id]?.let { return it }
        val parent = if (id == project.dir) null else (id.substringBeforeLast('/', "")).takeIf { project.dir.isEmpty() || "$it/".startsWith("${project.dir}/") }
        val module = Module(id, parent, project.config)
        modules[id] = module
        if (parent != null) addModule(parent, project)
        return module
    }

    // ---------------------------------------------------------------- declarations

    fun declare(files: List<FirFile>) {
        for (file in files) packages += file.packageDirective.packageFqName.asString()
        for (file in files) {
            val src = sourceOf(file) ?: continue
            for (declaration in file.declarations) declare(declaration, src, null, inObject = false, exported = true)
        }
    }

    private fun isFake(source: KtSourceElement?) = source == null || source.kind is KtFakeSourceElementKind

    /** The offset of a declaration's name, the identifier among its children. */
    private fun nameOffset(source: KtSourceElement): Int {
        try {
            val children = Ref<Array<LighterASTNode?>>()
            source.treeStructure.getChildren(source.lighterASTNode, children)
            children.get()?.firstOrNull { it?.tokenType == KtTokens.IDENTIFIER }?.let { return it.startOffset }
        } catch (_: Throwable) {
        }
        return source.startOffset
    }

    private fun visibility(value: Visibility): String = when (value) {
        Visibilities.Private, Visibilities.PrivateToThis -> "private"
        Visibilities.Protected -> "protected"
        Visibilities.Internal -> "internal"
        else -> "public"
    }

    /**
     * The annotations' simple names. One from a library is unresolved without the classpath — `@Entity` is an error
     * type then — so its name comes from the source as written.
     */
    private fun annotationNames(annotations: List<FirAnnotation>): List<String> = annotations.mapNotNull { annotation ->
        val typeRef = annotation.annotationTypeRef
        val written = ((typeRef as? FirErrorTypeRef)?.delegatedTypeRef as? FirUserTypeRef)?.qualifier?.lastOrNull()?.name?.asString()
        val resolved = (typeRef.coneTypeOrNull as? ConeClassLikeType)?.takeUnless { it is ConeErrorType }
            ?.lookupTag?.classId?.shortClassName?.asString()
        resolved ?: written
    }

    private fun add(
        source: KtSourceElement, src: Source, name: String, kind: String, parent: String?, exported: Boolean,
        visibility: String, static: Boolean = false, readonly: Boolean = false, decorators: List<String> = emptyList(),
        constructorLogic: Boolean = false, constant: Boolean = false, extends: String? = null, abstract: Boolean = false,
        dataShape: Boolean = false, supertypes: List<String> = emptyList(), implements: Boolean = false,
    ): String {
        val offset = nameOffset(source)
        val key = "${src.rel}:$offset"
        if (key in itemByKey) return key
        val (line, column) = src.position(offset)
        val item = Item(
            key, name, kind, src.module, src.rel, line, column, parent, exported, visibility, static, readonly,
            decorators, constructorLogic, constant, extends, abstract, dataShape, supertypes, implements,
        )
        items += item
        itemByKey[key] = item
        return key
    }

    /**
     * The supertypes a class lists, as written and without type arguments: `Package`, `AttributeConverter`,
     * `java.io.Serializable`. The implicit `Any` and `Enum` are not written, so not listed.
     */
    private fun supertypesOf(declaration: FirRegularClass): List<String> = declaration.superTypeRefs.mapNotNull { typeRef ->
        val user = ((typeRef as? FirResolvedTypeRef)?.delegatedTypeRef ?: typeRef) as? FirUserTypeRef
        user?.qualifier?.joinToString(".") { it.name.asString() }
    }

    /** The class a class extends: the one its constructors delegate to, not an interface it implements. */
    private fun superclassOf(declaration: FirRegularClass): String? {
        for (member in declaration.declarations) {
            val call = (member as? FirConstructor)?.delegatedConstructor ?: continue
            // An implicit call — `Any()`, `Enum()`, `Record()` — names no superclass the code chose.
            if (call.isThis || isFake(call.source)) continue
            val name = (call.constructedTypeRef.coneTypeOrNull as? ConeClassLikeType)?.lookupTag?.classId?.shortClassName?.asString()
            if (name != null && name != "Any") return name
        }
        return null
    }

    private fun declare(d: FirDeclaration, src: Source, parent: String?, inObject: Boolean, exported: Boolean) {
        if (isFake(d.source) && d.source?.kind != KtFakeSourceElementKind.PropertyFromParameter) return
        when (d) {
            is FirRegularClass -> {
                val status = d.status
                val shown = exported && status.visibility != Visibilities.Private
                // A companion object is the class's static side: its members belong to the class, as static ones.
                if (status.isCompanion && parent != null) {
                    classKey[d.symbol.classId] = parent
                    keyOf[d.symbol] = parent
                    for (member in d.declarations) declare(member, src, parent, inObject = true, exported = shown)
                    return
                }
                val kind = when (d.classKind) {
                    ClassKind.INTERFACE -> "interface"
                    ClassKind.ENUM_CLASS -> "enum"
                    ClassKind.ANNOTATION_CLASS -> "type"
                    else -> "class"
                }
                val annotations = annotationNames(d.annotations)
                val logic = d.declarations.any { it is FirAnonymousInitializer } ||
                    d.declarations.any { it is FirConstructor && !it.isPrimary && it.body?.statements?.isNotEmpty() == true }
                val key = add(
                    d.source!!, src, d.name.asString(), kind, parent, shown, visibility(status.visibility),
                    decorators = annotations, constructorLogic = logic, extends = superclassOf(d), supertypes = supertypesOf(d),
                    abstract = status.modality == Modality.ABSTRACT || status.modality == Modality.SEALED || d.classKind == ClassKind.INTERFACE,
                    dataShape = status.isData || status.isInline || annotations.any { it in DATA_ANNOTATIONS },
                )
                keyOf[d.symbol] = key
                classKey[d.symbol.classId] = key
                val isObject = d.classKind == ClassKind.OBJECT
                for (member in d.declarations) declare(member, src, key, inObject = isObject, exported = shown)
            }
            is FirTypeAlias -> {
                val key = add(d.source!!, src, d.name.asString(), "type", parent, exported && d.status.visibility != Visibilities.Private, visibility(d.status.visibility))
                keyOf[d.symbol] = key
                classKey[d.symbol.classId] = key
            }
            is FirNamedFunction -> {
                val status = d.status
                val key = add(
                    d.source!!, src, d.name.asString(), if (parent == null) "function" else "method", parent,
                    exported && status.visibility != Visibilities.Private, visibility(status.visibility), static = inObject,
                    decorators = annotationNames(d.annotations),
                    abstract = status.modality == Modality.ABSTRACT || (d.body == null && parent != null && status.modality != Modality.FINAL),
                    implements = status.isOverride,
                )
                keyOf[d.symbol] = key
                if (parent == null) functionKeys.getOrPut(d.symbol.callableId.asSingleFqName()) { ArrayList() } += key
            }
            is FirProperty -> {
                if (d.isLocal) return
                val status = d.status
                val computed = d.backingField == null || (d.getter != null && !isFake(d.getter?.source) && d.initializer == null && d.delegate == null)
                val kind = when {
                    parent == null -> "variable"
                    computed && d.getter?.body != null -> "accessor"
                    else -> "field"
                }
                keyOf[d.symbol] = add(
                    d.source!!, src, d.name.asString(), kind, parent, exported && status.visibility != Visibilities.Private,
                    visibility(status.visibility), static = inObject, readonly = d.isVal, decorators = annotationNames(d.annotations),
                    constant = status.isConst || (d.isVal && d.initializer is FirLiteralExpression && d.getter?.body == null),
                    abstract = status.modality == Modality.ABSTRACT,
                    implements = status.isOverride,
                )
            }
            is FirEnumEntry -> {
                keyOf[d.symbol] = add(
                    d.source!!, src, d.name.asString(), "enum-member", parent, exported, "public", static = true,
                    readonly = true, constant = true,
                )
            }
            else -> {}
        }
    }

    // ---------------------------------------------------------------- references

    /** Reads what a file refers to, once `declare` has seen every file. */
    fun reference(file: FirFile) {
        val src = sourceOf(file) ?: return
        val imported = file.imports.filter { !it.isAllUnder }.mapNotNull { directive ->
            directive.importedFqName?.let { (directive.aliasName ?: it.shortName()) to it }
        }.toMap()
        file.accept(Visitor(src, file.packageDirective.packageFqName, imported))
        for (directive in file.imports) {
            val name = directive.importedFqName?.asString() ?: continue
            if (packages.any { name == it || name.startsWith("$it.") }) continue
            val pkg = name.split('.').take(2).joinToString(".")
            val line = directive.source?.let { src.position(it.startOffset).first } ?: 1
            val edge = "${src.module}\u0000package:$pkg"
            if (edge !in edges) edges[edge] = Edge(src.module, "package:$pkg", "value", name, src.rel, line)
        }
    }

    private fun targetKey(symbol: FirBasedSymbol<*>?): String? {
        var s = symbol ?: return null
        if (s is FirBackingFieldSymbol) s = s.propertySymbol
        if (s is FirCallableSymbol<*>) s = s.unwrapFakeOverrides()
        if (s is FirConstructorSymbol) {
            val id = (s.fir.returnTypeRef.coneTypeOrNull as? ConeClassLikeType)?.lookupTag?.classId ?: return null
            return classKey[id]
        }
        if (s is FirClassLikeSymbol<*>) return classKey[s.classId] ?: keyOf[s]
        return keyOf[s]
    }

    private fun isLocal(expression: FirExpression?): Boolean {
        val access = expression as? FirQualifiedAccessExpression ?: return false
        val symbol = (access.calleeReference as? FirResolvedNamedReference)?.resolvedSymbol
        return symbol is FirPropertySymbol && symbol.isLocal
    }

    private inner class Visitor(private val src: Source, private val pkg: FqName, private val imported: Map<Name, FqName>) : FirVisitorVoid() {
        private val owners = ArrayList<String?>()
        private var functionDepth = 0
        private var decoratorDepth = 0
        private var objectDepth = 0
        private val mutated = IdentityHashMap<FirElement, Boolean>()
        // The types of constructor parameters: a dependency the class needs to be built, not only when it runs.
        private val injected = IdentityHashMap<FirElement, Boolean>()
        // Inside an Expo `Prop(...)` closure: the declaration that wires a view prop, whose writes set the view.
        private var propDepth = 0

        private val from: String? get() = owners.lastOrNull { it != null }

        // An error reference, or a raw one: the body of a lambda handed to an unresolved call is never resolved.
        private fun unresolvedName(reference: FirReference) {
            if (reference is FirNamedReference && reference !is FirResolvedNamedReference) {
                unresolvedNames += "${src.rel}: ${reference.name.asString()}"
            }
        }

        private fun bare(name: Name): List<String> {
            val full = imported[name] ?: pkg.child(name)
            return listOfNotNull(classKey[ClassId.topLevel(full)]) + functionKeys[full].orEmpty()
        }

        private fun emit(target: String, source: KtSourceElement?, access: String, onLocal: Boolean = false, handedOver: Boolean = false) {
            if (source == null) return
            val (line, column) = src.position(source.startOffset)
            val declaring = decoratorDepth > 0 || (propDepth > 0 && (access == "write" || access == "mutate"))
            references += Reference(target, from, src.module, src.rel, line, column, access, functionDepth > 0, declaring, onLocal, handedOver)
            val item = itemByKey[target] ?: return
            if (item.module == src.module) return
            val edge = edges.getOrPut(src.module + "\u0000" + item.module) {
                Edge(src.module, item.module, "type", item.module, src.rel, line)
            }
            if (access != "type") edge.kind = "value"
        }

        private inline fun within(key: String?, body: () -> Unit) {
            owners += key
            body()
            owners.removeAt(owners.size - 1)
        }

        private inline fun inFunction(body: () -> Unit) {
            functionDepth++
            body()
            functionDepth--
        }

        override fun visitElement(element: FirElement) {
            when (element) {
                is FirRegularClass -> within(keyOf[element.symbol]) {
                    val isObject = element.classKind == ClassKind.OBJECT
                    if (isObject) objectDepth++
                    element.acceptChildren(this)
                    if (isObject) objectDepth--
                }
                is FirNamedFunction -> if (!isFake(element.source)) within(keyOf[element.symbol]) {
                    // The signature is read where the function is declared; the body when it runs.
                    element.annotations.forEach { it.accept(this) }
                    element.receiverParameter?.accept(this)
                    element.valueParameters.forEach { it.accept(this) }
                    element.returnTypeRef.accept(this)
                    inFunction { element.body?.accept(this) }
                }
                is FirProperty -> {
                    if (element.isLocal) {
                        element.acceptChildren(this)
                        return
                    }
                    within(keyOf[element.symbol]) {
                        element.annotations.forEach { it.accept(this) }
                        element.returnTypeRef.accept(this)
                        element.receiverParameter?.accept(this)
                        // Top-level and object initializers run when the class loads; members' when an instance is made.
                        val eager = owners.size <= 1 || objectDepth > 0
                        if (!eager) functionDepth++
                        if (element.source?.kind != KtFakeSourceElementKind.PropertyFromParameter) element.initializer?.accept(this)
                        element.delegate?.accept(this)
                        if (!eager) functionDepth--
                        inFunction {
                            element.getter?.let { getter -> if (!isFake(getter.source)) getter.body?.accept(this) }
                            element.setter?.let { setter -> if (!isFake(setter.source)) setter.body?.accept(this) }
                        }
                    }
                }
                is FirConstructor -> {
                    element.valueParameters.forEach { injected[it.returnTypeRef] = true }
                    inFunction { element.acceptChildren(this) }
                }
                is FirAnonymousInitializer, is FirAnonymousFunction, is FirPropertyAccessor ->
                    inFunction { element.acceptChildren(this) }
                is FirAnnotation -> {
                    decoratorDepth++
                    element.acceptChildren(this)
                    decoratorDepth--
                }
                is FirVariableAssignment -> {
                    // `x++` and `x += 1` assign through a reference to the place they read: the place is the target.
                    val target = (element.lValue as? FirDesugaredAssignmentValueReferenceExpression)?.expressionRef?.value ?: element.lValue
                    if (target is FirQualifiedAccessExpression) {
                        val key = targetKey((target.calleeReference as? FirResolvedNamedReference)?.resolvedSymbol)
                        if (key != null) emit(key, target.calleeReference.source ?: target.source, "write", onLocal = isLocal(target.explicitReceiver))
                        target.explicitReceiver?.accept(this)
                    } else target.accept(this)
                    element.rValue.accept(this)
                }
                is FirFunctionCall -> {
                    val reference = element.calleeReference
                    if (reference is FirErrorNamedReference) unresolved++
                    val key = targetKey((reference as? FirResolvedNamedReference)?.resolvedSymbol)
                    // The same function in two source sets compiled together (`src/debug` and `src/release`) makes the
                    // call ambiguous: it calls each of them, whichever variant is built.
                    val ambiguous = ((reference as? FirErrorNamedReference)?.diagnostic as? ConeAmbiguityError)
                        ?.candidateSymbols?.mapNotNull { targetKey(it) }?.distinct().orEmpty()
                    if (key == null && ambiguous.isEmpty()) unresolvedName(reference)
                    if (key != null) emit(key, reference.source ?: element.source, "call")
                    else if (ambiguous.isNotEmpty()) ambiguous.forEach { emit(it, reference.source ?: element.source, "call") }
                    // `link.send(x)` on a property that holds a function calls the function: the receiver is the property
                    // itself, and nothing in it changes.
                    else if (element !is FirImplicitInvokeCall && reference is FirNamedReference && reference.name.asString() in MUTATORS && !isTextCall(reference))
                        element.explicitReceiver?.let { mutated[it] = true }
                    val prop = (reference as? FirNamedReference)?.name?.asString() == "Prop"
                    if (prop) propDepth++
                    element.acceptChildren(this)
                    if (prop) propDepth--
                }
                is FirCallableReferenceAccess -> {
                    val reference = element.calleeReference
                    // `x?.let(::Tag)` stays unresolved when the type of `x` comes from a library off the classpath: a
                    // bare `::Tag` is then the class or the top-level functions of that name, imported by the file or
                    // else in its own package, if there are any.
                    val key = targetKey((reference as? FirResolvedNamedReference)?.resolvedSymbol)
                    val keys = if (key != null) listOf(key) else (reference as? FirErrorNamedReference)
                        ?.takeIf { element.explicitReceiver == null }?.let { bare(it.name) }.orEmpty()
                    keys.forEach { emit(it, reference.source ?: element.source, "read", handedOver = true) }
                    if (keys.isEmpty()) unresolvedName(reference)
                    element.explicitReceiver?.accept(this)
                }
                is FirQualifiedAccessExpression -> {
                    val reference = element.calleeReference
                    if (reference is FirErrorNamedReference) unresolved++
                    unresolvedName(reference)
                    val symbol = (reference as? FirResolvedNamedReference)?.resolvedSymbol
                    if (symbol != null && symbol !is FirValueParameterSymbol && !(symbol is FirPropertySymbol && symbol.isLocal)) {
                        targetKey(symbol)?.let { key ->
                            val access = if (mutated.containsKey(element)) "mutate" else "read"
                            emit(key, reference.source ?: element.source, access, onLocal = access == "mutate" && isLocal(element.explicitReceiver))
                        }
                    }
                    element.acceptChildren(this)
                }
                is FirResolvedQualifier -> {
                    val symbol: FirBasedSymbol<*>? = element.qualifierSymbol
                    if (symbol != null && !isFake(element.source)) targetKey(symbol)?.let { emit(it, element.source, "read") }
                    element.acceptChildren(this)
                }
                is FirResolvedTypeRef -> {
                    if (!isFake(element.source)) {
                        // A constructor parameter's type is read when the class is built: a value dependency.
                        val inject = injected.containsKey(element)
                        val depth = functionDepth
                        if (inject) functionDepth = 0
                        val seen = HashSet<String>()
                        classIds(element.coneType) { id -> classKey[id]?.let { if (seen.add(it)) emit(it, element.source, if (inject) "read" else "type") } }
                        functionDepth = depth
                    }
                    element.annotations.forEach { it.accept(this) }
                }
                else -> element.acceptChildren(this)
            }
        }

        private fun classIds(type: ConeKotlinType, sink: (ClassId) -> Unit) {
            // A use of a type alias: the alias, then the type it stands for.
            type.abbreviatedType?.let { classIds(it, sink) }
            val bound = type.lowerBoundIfFlexible()
            if (bound is ConeClassLikeType) {
                sink(bound.lookupTag.classId)
                bound.typeArguments.forEach { argument -> (argument as? ConeKotlinTypeProjection)?.type?.let { classIds(it, sink) } }
            }
        }
    }

    // ---------------------------------------------------------------- output

    fun write(json: Json, frontend: String, backend: String, diagnostics: List<String>) = json.obj {
        field("protocol", 1)
        field("frontend", frontend)
        field("backend", backend)
        array("projects") {
            for (project in projects) obj {
                field("config", project.config)
                field("dir", project.dir)
                field("files", project.files)
            }
        }
        array("modules") {
            for (module in modules.values.sortedBy { it.id }) obj {
                field("id", module.id)
                field("parent", module.parent)
                array("files") { module.files.sorted().forEach { value(it) } }
                field("project", module.project)
            }
        }
        array("items") {
            for (item in items) obj {
                field("key", item.key)
                field("name", item.name)
                field("kind", item.kind)
                field("module", item.module)
                field("file", item.file)
                field("line", item.line)
                field("column", item.column)
                field("parent", item.parent)
                field("exported", item.exported)
                field("visibility", item.visibility)
                field("static", item.static)
                field("readonly", item.readonly)
                array("decorators") { item.decorators.forEach { value(it) } }
                field("forwardsTo", null)
                field("constructorLogic", item.constructorLogic)
                field("constant", item.constant)
                field("extends", item.extends)
                if (item.abstract) field("abstract", true)
                if (item.dataShape) field("dataShape", true)
                if (item.supertypes.isNotEmpty()) array("supertypes") { item.supertypes.forEach { value(it) } }
                if (item.implements) field("implements", true)
            }
        }
        array("references") {
            for (reference in references) obj {
                field("target", reference.target)
                field("from", reference.from)
                field("module", reference.module)
                field("file", reference.file)
                field("line", reference.line)
                field("column", reference.column)
                field("access", reference.access)
                field("inFunction", reference.inFunction)
                field("inDecorator", reference.inDecorator)
                field("onLocal", reference.onLocal)
                field("jsx", false)
                field("handedOver", reference.handedOver)
                raw("platforms", "[null]")
            }
        }
        array("imports") {
            for (edge in edges.values) obj {
                field("from", edge.from)
                field("to", edge.to)
                field("kind", edge.kind)
                field("reexport", false)
                field("specifier", edge.specifier)
                field("file", edge.file)
                field("line", edge.line)
                raw("platforms", "[null]")
            }
        }
        if (unresolvedNames.isNotEmpty()) array("unresolvedNames") { unresolvedNames.forEach { value(it) } }
        array("diagnostics") { diagnostics.forEach { value(it) } }
    }
}
