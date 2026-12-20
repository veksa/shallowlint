using System.Collections.Concurrent;
using System.Reflection;
using Microsoft.CodeAnalysis;
using Microsoft.CodeAnalysis.CSharp;

namespace Shallowlint.CSharp;

/// <summary>
/// Reads the C# of a repository into the model: one Roslyn compilation per assembly and per build the `#if`s tell
/// apart (Defines), against the standard library's declarations and, in Unity assemblies, a stub of the engine's
/// generic entry points. Items and references are the union over the builds.
/// </summary>
public static class Frontend
{
    public static Model Read(string root, IReadOnlyList<string> projects, IReadOnlyList<string> files, string? classpath)
    {
        var workspace = Workspace.Open(root, projects, files);
        // A file no assembly compiles (one a .csproj does not list) is no code of the model.
        var compiled = workspace.Assemblies.SelectMany(assembly => assembly.Files).ToHashSet();
        files = files.Where(compiled.Contains).ToList();
        var diagnostics = new List<string>(workspace.Diagnostics);
        var texts = new ConcurrentDictionary<string, string>();
        Parallel.ForEach(files, file => texts[file] = ReadText(root, file));
        var unityOf = workspace.Assemblies.SelectMany(assembly => assembly.Files.Select(file => (file, assembly.Unity))).ToDictionary();
        var treeCache = new ConcurrentDictionary<string, SyntaxTree>();
        var first = Parse(treeCache, texts, files, _ => []);
        var defines = Defines.Plan(files.Select(file => (file, first[file], unityOf[file])));
        foreach (var unread in defines.Unread.Take(8)) diagnostics.Add($"{unread}: a branch of #if no build of the {defines.Builds} read compiles");
        if (defines.Unread.Count > 8) diagnostics.Add($"… and {defines.Unread.Count - 8} more branches of #if not read");

        var library = References(root, classpath, diagnostics);
        var unity = library.Any(reference => Path.GetFileNameWithoutExtension(reference.Display) is "UnityEngine" or "UnityEngine.CoreModule")
            ? null : Stub("Unity", library);
        var model = new ModelBuilder(workspace, texts);
        Dictionary<string, SyntaxTree>? baseline = null;
        for (var build = 0; build < defines.Builds; build++)
        {
            // The first parse knows no symbols: it only finds the conditions. Build 0 has the default ones (DEBUG,
            // UNITY_EDITOR …), so it is parsed again like the others.
            var trees = Parse(treeCache, texts, files, file => defines.Of(first[file], build, unityOf[file]));
            var changed = build == 0 ? files.ToHashSet()
                : files.Where(file => !ReferenceEquals(trees[file], baseline![file]) && !SameActive(trees[file], baseline[file])).ToHashSet();
            if (build == 0) baseline = trees;
            else if (changed.Count == 0) continue;
            var compilations = Compile(workspace, trees, library, unity);
            var added = model.Declare(compilations, trees, changed);
            // Files of other builds bound again: the changed ones, and those that name what only this build declares.
            var bind = build == 0 ? changed : files.Where(file => changed.Contains(file) || model.Mentions(file, added)).ToHashSet();
            model.Refer(compilations, trees, bind);
        }
        diagnostics.AddRange(model.Diagnostics);
        return model.Build(projects, files, diagnostics);
    }

    private static bool SameActive(SyntaxTree a, SyntaxTree b) => a.GetRoot().DescendantTokens().Select(token => token.SpanStart)
        .SequenceEqual(b.GetRoot().DescendantTokens().Select(token => token.SpanStart));

    private static string ReadText(string root, string file)
    {
        try
        {
            return File.ReadAllText(Path.Combine(root, file)).Replace("\r\n", "\n");
        }
        catch (IOException)
        {
            return "";
        }
    }

    /// <summary>The trees of one read, by file and the symbols it was parsed with: a file no build changes is parsed once.</summary>
    private static Dictionary<string, SyntaxTree> Parse(ConcurrentDictionary<string, SyntaxTree> treeCache, IReadOnlyDictionary<string, string> texts,
        IReadOnlyList<string> files, Func<string, IEnumerable<string>> symbols)
    {
        var trees = new ConcurrentDictionary<string, SyntaxTree>();
        var symbolsOf = files.ToDictionary(file => file, file => symbols(file).ToList());
        Parallel.ForEach(files, file =>
        {
            var defined = symbolsOf[file];
            trees[file] = treeCache.GetOrAdd(file + "\0" + string.Join(' ', defined), _ =>
                CSharpSyntaxTree.ParseText(texts[file], Options.WithPreprocessorSymbols(defined), file));
        });
        return files.ToDictionary(file => file, file => trees[file]);
    }

    private static readonly CSharpParseOptions Options = new(LanguageVersion.Preview, DocumentationMode.None);

    /// <summary>The standard library's reference assemblies, carried inside the binary, and those the classpath file names.</summary>
    private static List<MetadataReference> References(string root, string? classpath, List<string> diagnostics)
    {
        var assembly = typeof(Frontend).Assembly;
        var references = assembly.GetManifestResourceNames().Where(name => name.StartsWith("ref/", StringComparison.Ordinal)).Order(StringComparer.Ordinal)
            .Select(name =>
            {
                using var stream = assembly.GetManifestResourceStream(name)!;
                return (MetadataReference)MetadataReference.CreateFromStream(stream, filePath: name);
            }).ToList();
        if (classpath is null) return references;
        foreach (var line in File.ReadAllLines(classpath).Select(line => line.Trim()).Where(line => line.Length > 0))
        {
            var path = Path.Combine(root, line);
            IEnumerable<string> dlls = Directory.Exists(path) ? Directory.EnumerateFiles(path, "*.dll").Order(StringComparer.Ordinal) : File.Exists(path) ? [path] : [];
            if (!dlls.Any()) diagnostics.Add($"classpath: no assembly at {line}");
            foreach (var dll in dlls)
            {
                try
                {
                    references.Add(MetadataReference.CreateFromFile(dll));
                }
                catch (Exception error) when (error is IOException or BadImageFormatException)
                {
                    diagnostics.Add($"classpath: {dll} not read: {error.Message}");
                }
            }
        }
        return references;
    }

    /// <summary>A stub carried inside the binary: the declarations through which code reaches its own types in a framework.</summary>
    private static MetadataReference Stub(string name, List<MetadataReference> library)
    {
        using var stream = typeof(Frontend).Assembly.GetManifestResourceStream($"stubs/{name}.cs")!;
        var text = new StreamReader(stream).ReadToEnd();
        var tree = CSharpSyntaxTree.ParseText(text, Options, $"stubs/{name}.cs");
        return CSharpCompilation.Create("shallowlint." + name, [tree], library, new CSharpCompilationOptions(OutputKind.DynamicallyLinkedLibrary)).ToMetadataReference();
    }

    private static Dictionary<SourceAssembly, CSharpCompilation> Compile(Workspace workspace, Dictionary<string, SyntaxTree> trees,
        List<MetadataReference> library, MetadataReference? unity)
    {
        var compilations = new Dictionary<SourceAssembly, CSharpCompilation>();
        foreach (var assembly in workspace.Assemblies)
        {
            var sources = assembly.Files.Select(file => trees[file]).ToList();
            var preamble = string.Concat(assembly.GlobalUsings.Distinct().Select(name => $"global using {name};\n")) +
                string.Concat(assembly.Friends.Order(StringComparer.Ordinal).Select(name => $"[assembly: System.Runtime.CompilerServices.InternalsVisibleTo(\"{name}\")]\n"));
            if (preamble != "") sources.Add(CSharpSyntaxTree.ParseText(preamble, Options, ""));
            var references = new List<MetadataReference>(library);
            if (assembly.Unity && unity is not null) references.Add(unity);
            references.AddRange(assembly.References.Where(compilations.ContainsKey).Select(reference => compilations[reference].ToMetadataReference()));
            compilations[assembly] = CSharpCompilation.Create(assembly.Name, sources, references,
                new CSharpCompilationOptions(OutputKind.DynamicallyLinkedLibrary, allowUnsafe: true, concurrentBuild: false,
                    metadataImportOptions: MetadataImportOptions.Public));
        }
        return compilations;
    }
}
