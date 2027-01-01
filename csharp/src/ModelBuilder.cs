using System.Collections.Concurrent;
using System.Text.RegularExpressions;
using Microsoft.CodeAnalysis;
using Microsoft.CodeAnalysis.CSharp;
using Microsoft.CodeAnalysis.CSharp.Syntax;

namespace Shallowlint.CSharp;

/// <summary>
/// Collects the items and references of every build into one model. An item is a type, or a method, property, field,
/// event or enum member of one; its key is the file and offset of its name, so the same declaration read in two
/// builds is one item. A module is a file, joined with the other files of a partial type it declares.
/// </summary>
public sealed partial class ModelBuilder(Workspace workspace, IReadOnlyDictionary<string, string> texts) : IDeclarations
{
    private readonly ConcurrentDictionary<string, Item> items = new();
    private readonly ConcurrentDictionary<Reference, byte> references = new();
    private readonly ConcurrentDictionary<string, byte> unresolved = new();
    private readonly ConcurrentDictionary<string, byte> implementing = new();
    private readonly ConcurrentDictionary<(string From, string Namespace), int> usings = new();
    private readonly ConcurrentDictionary<string, byte> namespaces = new();
    private readonly ConcurrentDictionary<string, string> partOf = new();
    private readonly ConcurrentDictionary<string, HashSet<string>> identifiers = new();
    private readonly HashSet<string> memberNames = [];
    private readonly HashSet<string> testFiles = [];
    public List<string> Diagnostics { get; } = [];

    // ------------------------------------------------------------------ declarations

    /// <summary>Declares the items of the files, and returns the names of those no earlier build declared.</summary>
    public HashSet<string> Declare(IReadOnlyDictionary<SourceAssembly, CSharpCompilation> compilations, IReadOnlyDictionary<string, SyntaxTree> trees, ISet<string> files)
    {
        var added = new ConcurrentDictionary<string, byte>();
        current = compilations;
        Parallel.ForEach(compilations, pair =>
        {
            var (assembly, compilation) = pair;
            foreach (var file in assembly.Files.Where(files.Contains))
            {
                var tree = trees[file];
                var semantic = compilation.GetSemanticModel(tree);
                foreach (var node in tree.GetRoot().DescendantNodes(node => node is CompilationUnitSyntax or BaseNamespaceDeclarationSyntax or TypeDeclarationSyntax))
                {
                    if (node is BaseNamespaceDeclarationSyntax space) namespaces.TryAdd(space.Name.ToString(), 0);
                    if (node is not (BaseTypeDeclarationSyntax or DelegateDeclarationSyntax)) continue;
                    if (semantic.GetDeclaredSymbol(node) is not INamedTypeSymbol type) continue;
                    foreach (var name in DeclareType(type, assembly)) added.TryAdd(name, 0);
                }
                if (assembly.Test || TestFramework().IsMatch(texts[file])) lock (testFiles) testFiles.Add(file);
            }
        });
        lock (memberNames) memberNames.UnionWith(items.Values.Where(item => item.Parent is not null).Select(item => item.Name));
        return added.Keys.ToHashSet();
    }

    [GeneratedRegex(@"^\s*using\s+(?:NUnit\.Framework|Xunit|Microsoft\.VisualStudio\.TestTools\.UnitTesting|TUnit\.Core)\s*;", RegexOptions.Multiline)]
    private static partial Regex TestFramework();

    /// <summary>Whether a file names one of the names: a use the first build's code may hold.</summary>
    public bool Mentions(string file, HashSet<string> names)
    {
        if (names.Count == 0) return false;
        var words = identifiers.GetOrAdd(file, _ => Words().Matches(texts[file]).Select(match => match.Value).ToHashSet());
        return words.Overlaps(names);
    }

    [GeneratedRegex(@"[\p{L}_][\p{L}\p{Nd}_]*")]
    private static partial Regex Words();

    private IEnumerable<string> DeclareType(INamedTypeSymbol type, SourceAssembly assembly)
    {
        if (type.IsExtension) yield break;
        var key = KeyOf(type);
        if (key is null) yield break;
        var parts = type.DeclaringSyntaxReferences.Select(part => part.SyntaxTree.FilePath).Where(texts.ContainsKey).Distinct().ToList();
        // A file with parts of two types whose main parts lie apart joins the ordinal-least main file, whatever order
        // the types were declared in.
        foreach (var part in parts.Where(part => part != FileOf(key)))
            partOf.AddOrUpdate(part, FileOf(key), (_, known) => string.CompareOrdinal(known, FileOf(key)) <= 0 ? known : FileOf(key));
        if (items.TryGetValue(key, out var known)) Mark(known, type);
        else
        {
            var containing = type.ContainingType is { IsExtension: false } outer ? KeyOf(outer) : null;
            var decorators = Decorators(type);
            // A type of the standard library's namespaces written into the repository (an attribute for an older
            // framework) is one the compiler uses by its name.
            if (type.ContainingNamespace?.ToDisplayString() is { } space && (space == "System" || space.StartsWith("System.", StringComparison.Ordinal)))
                decorators.Add("polyfill");
            var item = NewItem(key, type, type.TypeKind switch
            {
                TypeKind.Interface => "interface",
                TypeKind.Enum => "enum",
                TypeKind.Delegate => "type",
                _ => "class",
            }, containing) with
            {
                Decorators = decorators,
                Extends = Extends(type),
                Abstract = type.IsAbstract,
                DataShape = IsData(type),
                Supertypes = Supertypes(type),
                ConstructorLogic = type.InstanceConstructors.Any(HasLogic),
            };
            if (items.TryAdd(key, item)) yield return type.Name;
        }
        // An extension block's members are members of the static class around it.
        var members = type.GetMembers().Concat(type.GetTypeMembers().Where(inner => inner.IsExtension).SelectMany(inner => inner.GetMembers()));
        foreach (var member in members)
        {
            if (DeclareMember(member, key, assembly) is { } name) yield return name;
        }
        Implementations(type, assembly);
    }

    private string? DeclareMember(ISymbol member, string parent, SourceAssembly assembly)
    {
        if (member is INamedTypeSymbol) return null;
        var key = KeyOf(member);
        if (key is null) return null;
        if (items.TryGetValue(key, out var known))
        {
            Mark(known, member);
            return null;
        }
        Item? item = member switch
        {
            IMethodSymbol { MethodKind: MethodKind.Ordinary } method => NewItem(key, method, "method", parent) with
            {
                Abstract = method.IsAbstract,
                Implements = method.IsOverride || method.ExplicitInterfaceImplementations.Length > 0 ||
                    assembly.Unity && UnityMessages.Contains(method.Name) && method.ContainingType.BaseType is { SpecialType: not SpecialType.System_Object } ||
                    CalledFromJava(method.ContainingType),
                Decorators = IsMain(method) ? [.. Decorators(method), "main"] : Decorators(method),
            },
            IPropertySymbol { IsIndexer: false } property => NewItem(key, property, PropertyKind(property), parent) with
            {
                Readonly = property.SetMethod is null || property.SetMethod.IsInitOnly,
                Abstract = property.IsAbstract,
                Implements = property.IsOverride || IsExplicit(property),
            },
            IFieldSymbol { AssociatedSymbol: null } field when field.ContainingType.TypeKind == TypeKind.Enum =>
                NewItem(key, field, "enum-member", parent) with { Static = true, Readonly = true, Constant = true },
            IFieldSymbol { AssociatedSymbol: null } field => NewItem(key, field, "field", parent) with
            {
                Readonly = field.IsReadOnly || field.IsConst,
                Constant = field.IsConst || field.IsStatic && field.IsReadOnly && HasConstantValue(field),
            },
            IEventSymbol @event => NewItem(key, @event, "accessor", parent) with { Implements = @event.IsOverride || IsExplicit(@event) },
            _ => null,
        };
        if (item is null || !items.TryAdd(key, item)) return null;
        return member.Name;
    }

    /// <summary>
    /// `int IDoor.Width`: a property or an event only its interface can call. Read off the syntax: an interface nothing
    /// resolves (a package's) leaves the symbol with no implementation.
    /// </summary>
    private static bool IsExplicit(ISymbol member) => member.DeclaringSyntaxReferences
        .Any(part => part.GetSyntax() is BasePropertyDeclarationSyntax { ExplicitInterfaceSpecifier: not null });

    /// <summary>A proxy of a Java interface: Java calls its methods by their names.</summary>
    private static bool CalledFromJava(INamedTypeSymbol type)
    {
        for (var @base = type.BaseType; @base is not null; @base = @base.BaseType)
            if (@base.Name == "AndroidJavaProxy") return true;
        return false;
    }

    /// <summary>An auto-property, or a record's positional one: it only keeps a value.</summary>
    private static bool IsStored(IPropertySymbol property) => property.DeclaringSyntaxReferences.FirstOrDefault()?.GetSyntax() switch
    {
        PropertyDeclarationSyntax declaration => declaration.ExpressionBody is null && declaration.AccessorList is { } list &&
            list.Accessors.All(accessor => accessor.Body is null && accessor.ExpressionBody is null) &&
            property.ContainingType.TypeKind != TypeKind.Interface && !property.IsAbstract && !property.IsExtern,
        ParameterSyntax => true,
        _ => false,
    };

    /// <summary>
    /// A property is a field when it only stores a value others can change: an auto-property they may set, or a static one
    /// that hands out a collection. One others can only read, or one with code, is an accessor, a static one too:
    /// `static bool IsOpen { get; private set; }` is a question to its type, as `static bool IsOpen => isOpen` is.
    /// </summary>
    private static string PropertyKind(IPropertySymbol property)
    {
        if (!IsStored(property)) return "accessor";
        // `{ private get; set; }` is an input others hand in, as a method would take it: not state they share.
        if (property.GetMethod is { } getter && getter.DeclaredAccessibility < property.DeclaredAccessibility) return "accessor";
        var settable = property.SetMethod is { } setter && setter.DeclaredAccessibility >= property.DeclaredAccessibility;
        return settable || property.IsStatic && IsCollection(property.Type) ? "field" : "accessor";
    }

    /// <summary>A collection whoever holds it can change: an array, a `List`, an `ICollection`; not an `IReadOnlyList` or an immutable one.</summary>
    private static bool IsCollection(ITypeSymbol type) => type is IArrayTypeSymbol ||
        type.ContainingNamespace?.ToString() is not ("System.Collections.Immutable" or "System.Collections.Frozen") &&
        type.AllInterfaces.Append(type).Any(one => one.Name == "ICollection");

    private static bool HasConstantValue(IFieldSymbol field) =>
        field.DeclaringSyntaxReferences.FirstOrDefault()?.GetSyntax() is VariableDeclaratorSyntax { Initializer.Value: LiteralExpressionSyntax };

    private static bool IsMain(IMethodSymbol method) =>
        method.Name == "Main" && method.IsStatic && method.ContainingType.ContainingType is null;

    private Item NewItem(string key, ISymbol symbol, string kind, string? parent)
    {
        var file = FileOf(key);
        var offset = int.Parse(key[(key.LastIndexOf(':') + 1)..]);
        var position = symbol.Locations.First(location => location.IsInSource && location.SourceTree!.FilePath == file && location.SourceSpan.Start == offset)
            .GetLineSpan().StartLinePosition;
        var visibility = Visibility(symbol);
        return new Item(key, symbol.Name, kind, file, position.Line + 1, position.Character + 1)
        {
            Parent = parent,
            Exported = visibility != "private" && (parent is null || items.TryGetValue(parent, out var outer) && outer.Exported),
            Visibility = visibility,
            Static = symbol.IsStatic || symbol is IFieldSymbol { IsConst: true },
            Decorators = Decorators(symbol),
        };
    }

    private static string Visibility(ISymbol symbol) => symbol.DeclaredAccessibility switch
    {
        Accessibility.Public => "public",
        Accessibility.Internal => "internal",
        Accessibility.Protected or Accessibility.ProtectedOrInternal => "protected",
        // `private protected`: subclasses inside the assembly only.
        Accessibility.ProtectedAndInternal => "internal",
        _ when symbol is INamedTypeSymbol { IsFileLocal: false, ContainingType: null } => "internal",
        _ => "private",
    };

    /// <summary>The attributes, by their name without `Attribute`; those that only talk to the compiler or a reader are left out.</summary>
    private static List<string> Decorators(ISymbol symbol) => symbol.GetAttributes()
        .Select(attribute => attribute.AttributeClass is { TypeKind: not TypeKind.Error } type ? type.Name : WrittenName(attribute))
        .Select(name => name.EndsWith("Attribute", StringComparison.Ordinal) && name.Length > 9 ? name[..^9] : name)
        .Where(name => name != "" && !Inert.Contains(name)).Distinct().ToList();

    /// <summary>Adds to an item of an earlier build the attributes only this one compiles: `#if !DEBUG` above one line.</summary>
    private static void Mark(Item item, ISymbol symbol)
    {
        var decorators = Decorators(symbol);
        lock (item)
            if (decorators.Except(item.Decorators).ToList() is { Count: > 0 } more) item.Decorators = [.. item.Decorators, .. more];
    }

    private static string WrittenName(AttributeData attribute) =>
        attribute.ApplicationSyntaxReference?.GetSyntax() is AttributeSyntax syntax ? syntax.Name.ToString().Split('.')[^1] : "";

    /// <summary>Attributes that change nothing about who calls what.</summary>
    private static readonly HashSet<string> Inert =
    [
        "MethodImpl", "Obsolete", "Pure", "MustUseReturnValue", "CanBeNull", "NotNull", "NotNullWhen", "MaybeNull", "MaybeNullWhen",
        "DebuggerStepThrough", "DebuggerHidden", "DebuggerDisplay", "DebuggerBrowsable", "DebuggerNonUserCode", "ExcludeFromCodeCoverage",
        "SuppressMessage", "MemberNotNull", "MemberNotNullWhen", "DoesNotReturn", "NotNullIfNotNull", "AllowNull", "DisallowNull",
        "Description", "DisplayName", "Category", "EditorBrowsable", "Browsable", "CompilerGenerated", "GeneratedCode",
        "Tooltip", "Header", "Space", "Range", "Min", "Multiline", "TextArea", "HideInInspector", "ReadOnly", "SkipLocalsInit",
        "StructLayout", "FieldOffset", "Flags", "NonSerialized", "FormerlySerializedAs", "AggressiveInlining", "Conditional",
        "UsedImplicitly", "PublicAPI", "Nullable", "NullableContext", "IsReadOnly", "Experimental", "RequiresUnreferencedCode",
        "DynamicallyAccessedMembers", "UnscopedRef", "StringSyntax", "ConstantExpected", "CallerMemberName", "CallerFilePath",
        "CallerLineNumber", "CallerArgumentExpression", "Localizable", "AssemblyIsEditorAssembly", "SerializeField",
    ];

    /// <summary>The class a class extends, as written: not object, and not a struct's or an enum's implicit base.</summary>
    private static string? Extends(INamedTypeSymbol type) =>
        type is { TypeKind: TypeKind.Class, BaseType: { SpecialType: not SpecialType.System_Object } @base } ? @base.Name : null;

    private static List<string> Supertypes(INamedTypeSymbol type) => type.DeclaringSyntaxReferences
        .Select(part => part.GetSyntax()).OfType<BaseTypeDeclarationSyntax>()
        .SelectMany(part => part.BaseList?.Types ?? default).Select(written => Unqualified(written.Type)).Distinct().ToList();

    private static string Unqualified(TypeSyntax type) => type switch
    {
        QualifiedNameSyntax qualified => Unqualified(qualified.Right),
        AliasQualifiedNameSyntax alias => Unqualified(alias.Name),
        GenericNameSyntax generic => generic.Identifier.ValueText,
        SimpleNameSyntax simple => simple.Identifier.ValueText,
        _ => type.ToString(),
    };

    /// <summary>Data: a record, an all-public struct, a class marked to be serialized, or a static class of constants.</summary>
    private static bool IsData(INamedTypeSymbol type)
    {
        if (type.IsRecord || type.TypeKind == TypeKind.Enum) return true;
        // A struct or class of open fields and stored properties only, with no behaviour: a bag of values its users
        // fill and read (a parameter object), not an object that hides them.
        var instance = type.GetMembers().Where(member => !member.IsStatic && !member.IsImplicitlyDeclared).ToList();
        var bag = instance.Count > 0 && instance.All(member => member switch
        {
            IFieldSymbol { AssociatedSymbol: IPropertySymbol } => true,
            IFieldSymbol or IPropertySymbol { IsIndexer: false } => member.DeclaredAccessibility is Accessibility.Public or Accessibility.Internal or Accessibility.ProtectedOrInternal &&
                (member is not IPropertySymbol property || IsStored(property)),
            IMethodSymbol { MethodKind: MethodKind.Constructor } constructor => !HasLogic(constructor),
            IMethodSymbol { MethodKind: MethodKind.PropertyGet or MethodKind.PropertySet } => true,
            _ => false,
        });
        if (type.TypeKind == TypeKind.Struct) return bag;
        if (bag && type.TypeKind == TypeKind.Class && !type.IsAbstract && type.BaseType is { SpecialType: SpecialType.System_Object }) return true;
        if (type.IsStatic)
            return type.GetMembers().All(member => member is IFieldSymbol { IsConst: true } or IFieldSymbol { IsReadOnly: true } or INamedTypeSymbol || member.IsImplicitlyDeclared);
        var marked = type.GetAttributes().Any(attribute => DataAttributes.Contains(attribute.AttributeClass?.Name.Replace("Attribute", "") ?? ""));
        return marked && type.BaseType is { SpecialType: SpecialType.System_Object };
    }

    private static readonly HashSet<string> DataAttributes = ["Serializable", "DataContract", "Table", "JsonObject", "MessagePackObject", "ProtoContract", "Owned", "Keyless"];

    /// <summary>A constructor that does more than store its parameters and call its base.</summary>
    private static bool HasLogic(IMethodSymbol constructor) => constructor.DeclaringSyntaxReferences.Select(part => part.GetSyntax()).OfType<ConstructorDeclarationSyntax>()
        .Any(syntax => syntax.ExpressionBody is { Expression: not AssignmentExpressionSyntax } ||
            syntax.Body?.Statements.Any(statement => statement is not ExpressionStatementSyntax { Expression: AssignmentExpressionSyntax { Right: IdentifierNameSyntax or LiteralExpressionSyntax } }) == true);

    /// <summary>The members through which a type meets its interfaces, in the type or a base: called through the interface.</summary>
    private void Implementations(INamedTypeSymbol type, SourceAssembly assembly)
    {
        foreach (var @interface in type.AllInterfaces)
        {
            if (@interface.TypeKind == TypeKind.Error) continue;
            foreach (var member in @interface.GetMembers())
                if ((type.FindImplementationForInterfaceMember(member) ?? Namesake(type, member)) is { } implementation && KeyOf(implementation) is { } key) implementing.TryAdd(key, 0);
        }
        // An interface the code names and nothing resolves (a library's) may be met by any public method.
        var unknown = type.DeclaringSyntaxReferences.Select(part => part.GetSyntax()).OfType<BaseTypeDeclarationSyntax>()
            .SelectMany(part => part.BaseList?.Types ?? default)
            .Select((written, index) => (written, index))
            .Any(pair => (pair.index > 0 || InterfaceName().IsMatch(Unqualified(pair.written.Type))) &&
                Compilation(assembly)?.GetSemanticModel(pair.written.SyntaxTree).GetTypeInfo(pair.written.Type).Type is null or { TypeKind: TypeKind.Error });
        if (!unknown) return;
        foreach (var member in type.GetMembers().Where(member => member.DeclaredAccessibility == Accessibility.Public && member is IMethodSymbol or IPropertySymbol or IEventSymbol))
            if (KeyOf(member) is { } key) implementing.TryAdd(key, 0);
    }

    /// <summary>
    /// The method that meets an interface's one where the compiler finds none: a type nothing resolves (a package's, or
    /// `Rect` of Unity) is never the same type to it in two assemblies. Told by the name and the number of parameters, and
    /// among overloads by the names of their types.
    /// </summary>
    private static IMethodSymbol? Namesake(INamedTypeSymbol type, ISymbol member)
    {
        if (member is not IMethodSymbol { IsAbstract: true, MethodKind: MethodKind.Ordinary } wanted) return null;
        for (var @class = type; @class is { TypeKind: not TypeKind.Interface }; @class = @class.BaseType)
        {
            var namesakes = @class.GetMembers(wanted.Name).OfType<IMethodSymbol>()
                .Where(own => own.DeclaredAccessibility == Accessibility.Public && own.Parameters.Length == wanted.Parameters.Length).ToList();
            if (namesakes.Count > 0) return namesakes.Find(own => TypeNames(own).SequenceEqual(TypeNames(wanted))) ?? namesakes[0];
        }
        return null;
    }

    private static IEnumerable<string> TypeNames(IMethodSymbol method) => method.Parameters.Select(parameter => parameter.Type.Name);

    [GeneratedRegex("^I[A-Z]")]
    private static partial Regex InterfaceName();

    private IReadOnlyDictionary<SourceAssembly, CSharpCompilation>? current;

    private CSharpCompilation? Compilation(SourceAssembly assembly) => current?.GetValueOrDefault(assembly);

    /// <summary>The messages Unity sends by name to scripts, editors and asset processors.</summary>
    private static readonly HashSet<string> UnityMessages =
    [
        "Awake", "Start", "Update", "FixedUpdate", "LateUpdate", "OnEnable", "OnDisable", "OnDestroy", "OnValidate", "Reset", "OnGUI",
        "OnApplicationPause", "OnApplicationFocus", "OnApplicationQuit", "OnBecameVisible", "OnBecameInvisible",
        "OnCollisionEnter", "OnCollisionStay", "OnCollisionExit", "OnCollisionEnter2D", "OnCollisionStay2D", "OnCollisionExit2D",
        "OnTriggerEnter", "OnTriggerStay", "OnTriggerExit", "OnTriggerEnter2D", "OnTriggerStay2D", "OnTriggerExit2D",
        "OnControllerColliderHit", "OnJointBreak", "OnJointBreak2D", "OnParticleCollision", "OnParticleTrigger", "OnParticleSystemStopped",
        "OnParticleUpdateJobScheduled", "OnMouseDown", "OnMouseUp", "OnMouseEnter", "OnMouseExit", "OnMouseOver", "OnMouseDrag",
        "OnMouseUpAsButton", "OnDrawGizmos", "OnDrawGizmosSelected", "OnRenderObject", "OnWillRenderObject", "OnPreCull", "OnPreRender",
        "OnPostRender", "OnRenderImage", "OnAnimatorMove", "OnAnimatorIK", "OnAudioFilterRead", "OnRectTransformDimensionsChange",
        "OnRectTransformRemoved", "OnBeforeTransformParentChanged", "OnTransformParentChanged", "OnTransformChildrenChanged",
        "OnCanvasGroupChanged", "OnCanvasHierarchyChanged", "OnDidApplyAnimationProperties", "OnLevelWasLoaded",
        "OnServerInitialized", "OnConnectedToServer", "OnDisconnectedFromServer", "OnPlayerConnected", "OnPlayerDisconnected",
        "OnInspectorGUI", "OnSceneGUI", "OnHeaderGUI", "OnPreviewGUI", "HasPreviewGUI", "OnInteractivePreviewGUI", "GetPreviewTitle",
        "RenderStaticPreview", "OnPreviewSettings", "CreateInspectorGUI", "RequiresConstantRepaint", "UseDefaultMargins",
        "OnSelectionChange", "OnFocus", "OnLostFocus", "OnHierarchyChange", "OnProjectChange", "OnInspectorUpdate", "CreateGUI",
        "ShowButton", "AddItemsToMenu", "ModifierKeysChanged", "OnWizardCreate", "OnWizardUpdate", "OnWizardOtherButton",
        "OnPreprocessTexture", "OnPostprocessTexture", "OnPreprocessModel", "OnPostprocessModel", "OnPreprocessAudio",
        "OnPostprocessAudio", "OnPostprocessAllAssets", "OnPreprocessAsset", "OnPostprocessPrefab", "OnPostprocessMaterial",
        "OnAssignMaterialModel", "OnPostprocessGameObjectWithUserProperties", "OnPreprocessAnimation", "OnPostprocessAnimation",
        "OnPostprocessSprites", "OnPreprocessSpeedTree", "OnPostprocessSpeedTree", "OnPostprocessMeshHierarchy",
        "OnPreprocessCameraDescription", "OnPreprocessLightDescription", "OnPreprocessMaterialDescription", "OnPostprocessCubemap",
        "OnPostprocessTexture3D", "OnPostprocessTexture2DArray", "GetPostprocessOrder", "GetVersion", "OnStateEnter", "OnStateUpdate",
        "OnStateExit", "OnStateMove", "OnStateIK", "OnStateMachineEnter", "OnStateMachineExit", "OnBeforeSerialize", "OnAfterDeserialize",
        "GatherDependenciesFromSourceFile",
    ];

    // ------------------------------------------------------------------ keys

    private readonly ConcurrentDictionary<ISymbol, string?> keys = new(SymbolEqualityComparer.Default);

    /// <summary>
    /// The key of a declaration of the repository: the file and offset of its name. A partial type is keyed at its
    /// main part — not a generated one, then the file named after it, then the shortest path.
    /// </summary>
    public string? KeyOf(ISymbol symbol) => keys.GetOrAdd(symbol, s =>
    {
        var location = s.Locations.Where(location => location.IsInSource && texts.ContainsKey(location.SourceTree!.FilePath))
            .OrderBy(location => Generated(location.SourceTree!.FilePath) ? 1 : 0)
            .ThenBy(location => Paths.Stem(location.SourceTree!.FilePath).Split('.')[0] == s.Name ? 0 : 1)
            .ThenBy(location => location.SourceTree!.FilePath.Length)
            .ThenBy(location => location.SourceTree!.FilePath, StringComparer.Ordinal)
            .ThenBy(location => location.SourceSpan.Start).FirstOrDefault();
        return location is null ? null : $"{location.SourceTree!.FilePath}:{location.SourceSpan.Start}";
    });

    private static string FileOf(string key) => key[..key.LastIndexOf(':')];

    private bool Generated(string file) => GeneratedReason(file) is not null;

    /// <summary>Why a file counts as generated: its name (`.g.cs`, `.Designer.cs`, `.Generated.cs`) or a marker near its top.</summary>
    private string? GeneratedReason(string file) =>
        GeneratedName().IsMatch(file) ? "generated name" :
        texts.TryGetValue(file, out var text) && GeneratedHeader().IsMatch(text.Length > 600 ? text[..600] : text) ? "generated marker" : null;

    [GeneratedRegex(@"\.(?:g|g\.i|designer|generated|AssemblyInfo|AssemblyAttributes)\.cs$", RegexOptions.IgnoreCase)]
    private static partial Regex GeneratedName();

    [GeneratedRegex(@"<auto-?generated|@generated|DO NOT EDIT", RegexOptions.IgnoreCase)]
    private static partial Regex GeneratedHeader();

    public Item? ItemAt(string key) => items.GetValueOrDefault(key);

    // ------------------------------------------------------------------ references

    public void Refer(IReadOnlyDictionary<SourceAssembly, CSharpCompilation> compilations, IReadOnlyDictionary<string, SyntaxTree> trees, ISet<string> files)
    {
        current = compilations;
        var work = compilations.SelectMany(pair => pair.Key.Files.Where(files.Contains).Select(file => (pair.Key, pair.Value, file))).ToList();
        Parallel.ForEach(work, entry =>
        {
            var (assembly, compilation, file) = entry;
            new Walker(this, compilation.GetSemanticModel(trees[file]), file).Visit(trees[file].GetRoot());
        });
    }

    public void Add(Reference reference) => references.TryAdd(reference, 0);

    public void Unresolved(string file, string name)
    {
        if (memberNames.Contains(name)) unresolved.TryAdd($"{file}: {name}", 0);
    }

    public void Using(string file, string name) => usings.AddOrUpdate((file, name), _ => 0, (_, line) => line);

    // ------------------------------------------------------------------ output

    public Model Build(IReadOnlyList<string> projects, IReadOnlyList<string> files, List<string> diagnostics)
    {
        foreach (var key in implementing.Keys) if (items.TryGetValue(key, out var item)) item.Implements = true;
        // A generated file was read for resolution, but it is no code of the repository: its declarations, the
        // references from it and its file in a module are left out, as the other frontends leave theirs.
        var generated = files.Select(file => (File: file, Reason: GeneratedReason(file))).Where(pair => pair.Reason is not null)
            .OrderBy(pair => pair.File, StringComparer.Ordinal).ToList();
        // But a program runs it, so what it uses is in use; a test keeps nothing in use, whoever wrote it.
        var uses = new SortedSet<string>(StringComparer.Ordinal);
        if (generated.Count > 0)
        {
            var left = generated.Select(pair => pair.File).ToHashSet();
            foreach (var key in items.Where(pair => left.Contains(pair.Value.File)).Select(pair => pair.Key).ToList()) items.TryRemove(key, out _);
            foreach (var reference in references.Keys.Where(reference => left.Contains(reference.File)).ToList())
            {
                references.TryRemove(reference, out _);
                if (items.ContainsKey(reference.Target) && !testFiles.Contains(reference.File)) uses.Add(reference.Target);
            }
            files = files.Where(file => !left.Contains(file)).ToList();
        }
        // A module is a file without its extension, joined with the other files of its partial types.
        var moduleOf = files.ToDictionary(file => file, file => Main(file)[..^Path.GetExtension(Main(file)).Length]);
        var modules = new SortedDictionary<string, (string? Parent, string Project, List<string> Files)>(StringComparer.Ordinal);
        foreach (var file in files.Order(StringComparer.Ordinal))
        {
            var project = workspace.ProjectOf(file);
            Add(moduleOf[file], project).Files.Add(file);
        }
        var orderedItems = items.Values.OrderBy(item => item.File, StringComparer.Ordinal).ThenBy(item => Offset(item.Key)).ToList();
        foreach (var item in orderedItems) item.Module = moduleOf[item.File];
        var orderedReferences = references.Keys.OrderBy(reference => reference.File, StringComparer.Ordinal).ThenBy(reference => reference.Line)
            .ThenBy(reference => reference.Column).ThenBy(reference => reference.Target, StringComparer.Ordinal).ThenBy(reference => reference.Access)
            .ThenBy(reference => reference.From, StringComparer.Ordinal).ThenBy(reference => reference.InFunction).ThenBy(reference => reference.InDecorator)
            .ThenBy(reference => reference.OnLocal).ThenBy(reference => reference.HandedOver).ThenBy(reference => reference.Owned)
            .ThenBy(reference => reference.Subclass).ToList();
        var edges = new Dictionary<(string, string), Edge>();
        foreach (var reference in orderedReferences)
        {
            var from = moduleOf[reference.File];
            if (!items.TryGetValue(reference.Target, out var target) || target.Module == from) continue;
            var kind = reference.Access == Access.Type ? "type" : "value";
            if (edges.TryGetValue((from, target.Module), out var edge))
            {
                if (kind == "value" && edge.Kind == "type") edges[(from, target.Module)] = edge with { Kind = "value" };
                continue;
            }
            edges[(from, target.Module)] = new Edge(from, target.Module, kind, target.Module, reference.File, reference.Line);
        }
        var declared = namespaces.Keys.ToHashSet();
        foreach (var ((file, name), line) in usings.OrderBy(pair => pair.Key.From, StringComparer.Ordinal).ThenBy(pair => pair.Key.Namespace, StringComparer.Ordinal))
        {
            if (!moduleOf.ContainsKey(file)) continue;
            if (declared.Any(space => space == name || space.StartsWith(name + ".", StringComparison.Ordinal) || name.StartsWith(space + ".", StringComparison.Ordinal))) continue;
            var package = "package:" + string.Join('.', name.Split('.').Take(2));
            edges.TryAdd((moduleOf[file], package), new Edge(moduleOf[file], package, "value", name, file, line));
        }
        return new Model
        {
            Projects = projects.Order(StringComparer.Ordinal).Select(project => new ProjectSummary(workspace.ConfigOf(project), project,
                files.Count(file => workspace.ProjectOf(file) == project))).Where(project => project.Files > 0).ToList(),
            Modules = modules.Select(pair => new Module(pair.Key, pair.Value.Parent, pair.Value.Project, pair.Value.Files)).ToList(),
            Items = orderedItems,
            References = orderedReferences,
            Edges = edges.Values.ToList(),
            Diagnostics = diagnostics,
            UnresolvedNames = unresolved.Keys.Order(StringComparer.Ordinal).ToList(),
            Tests = testFiles.Where(moduleOf.ContainsKey).Order(StringComparer.Ordinal).ToList(),
            Generated = generated.Select(pair => (pair.File, pair.Reason!)).ToList(),
            LeftOutUses = uses.ToList(),
        };

        (string? Parent, string Project, List<string> Files) Add(string id, string project)
        {
            if (modules.TryGetValue(id, out var module)) return module;
            var parent = id == project ? null : Paths.Folder(id);
            // A project at the root has no folder module above its own folders.
            if (parent is not null && (parent == "" || !Paths.Within(parent, project))) parent = null;
            modules[id] = module = (parent, workspace.ConfigOf(project), []);
            if (parent is not null) Add(parent, project);
            return module;
        }
    }

    private static int Offset(string key) => int.Parse(key[(key.LastIndexOf(':') + 1)..]);

    /// <summary>The file a file's module is named after: its own, or the main part of a partial type it holds a part of.</summary>
    private string Main(string file)
    {
        for (var guard = 0; guard < 16 && partOf.TryGetValue(file, out var main) && main != file; guard++) file = main;
        return file;
    }
}
