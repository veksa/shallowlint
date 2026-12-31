using System.Text.Json;
using System.Text.RegularExpressions;
using System.Xml;
using System.Xml.Linq;

namespace Shallowlint.CSharp;

/// <summary>A set of files compiled together: a .csproj, a Unity assembly definition, or a predefined Unity assembly.</summary>
public sealed class SourceAssembly(string name, string folder, string project)
{
    public string Name { get; set; } = name;
    public string Folder { get; } = folder;
    /// <summary>The folder of the project shallowlint asked for that the files are in.</summary>
    public string Project { get; } = project;
    public List<string> Files { get; } = [];
    public bool Unity { get; init; }
    public bool Test { get; set; }
    /// <summary>An assembly definition Unity's predefined assemblies see: not `"autoReferenced": false`.</summary>
    public bool AutoReferenced { get; init; } = true;
    public HashSet<SourceAssembly> References { get; } = [];
    /// <summary>Names of assemblies that see the internal members, as build files say it; attributes in the code are read by Roslyn.</summary>
    public HashSet<string> Friends { get; } = [];
    public List<string> GlobalUsings { get; } = [];
}

/// <summary>Sorts the repository's C# files into the assemblies its build files describe, and links those.</summary>
public sealed partial class Workspace
{
    private readonly string root;
    private readonly IReadOnlyList<string> projects;
    private readonly Dictionary<string, SourceAssembly> assemblies = [];
    private readonly Dictionary<string, Definition?> definitions = [];
    private readonly Dictionary<string, string> definitionByGuid = [];
    private readonly List<string> diagnostics = [];

    /// <summary>A build file that owns the sources of its folder: its path and what it says.</summary>
    private sealed record Definition(string File, JsonElement? Asmdef, XElement? Project);

    /// <summary>A project file, or a Directory.Build.props above it, and the folder it is in.</summary>
    private sealed record Layer(XElement Root, string Folder);

    private Workspace(string root, IReadOnlyList<string> projects)
    {
        this.root = root;
        this.projects = projects.OrderByDescending(project => project.Length).ToList();
    }

    public IReadOnlyList<string> Diagnostics => diagnostics;

    /// <summary>Every assembly with files, the referenced before those that refer to them.</summary>
    public IReadOnlyList<SourceAssembly> Assemblies { get; private set; } = [];

    public static Workspace Open(string root, IReadOnlyList<string> projects, IReadOnlyList<string> files)
    {
        var workspace = new Workspace(root, projects);
        foreach (var file in files) workspace.Place(file);
        foreach (var (key, assembly) in workspace.assemblies.ToList()) workspace.Link(key, assembly);
        workspace.Assemblies = workspace.Ordered();
        return workspace;
    }

    public string ProjectOf(string file) => projects.FirstOrDefault(project => Paths.Within(file, project)) ?? "";

    /// <summary>The build file a project is named after: its Unity version file, its .csproj, or `*.cs` for loose files.</summary>
    public string ConfigOf(string project)
    {
        if (UnityMarker(project) is { } marker) return marker;
        return FilesIn(project, ".csproj").FirstOrDefault() ?? "*.cs";
    }

    /// <summary>The files that make a folder a Unity project, as the descriptor of shallowlint lists its markers.</summary>
    private static readonly string[] UnityMarkers = ["ProjectSettings/ProjectVersion.txt"];

    private string? UnityMarker(string folder) =>
        UnityMarkers.Select(marker => Paths.Join(folder, marker)).FirstOrDefault(marker => File.Exists(Absolute(marker)));

    private bool IsUnityProject(string folder) => UnityMarker(folder) is not null;

    private string Absolute(string path) => Path.Combine(root, path);

    private IEnumerable<string> FilesIn(string folder, string extension)
    {
        var absolute = Absolute(folder);
        if (!Directory.Exists(absolute)) return [];
        return Directory.EnumerateFiles(absolute, "*" + extension).Where(file => file.EndsWith(extension, StringComparison.OrdinalIgnoreCase))
            .Select(file => Paths.Join(folder, Path.GetFileName(file))).Order(StringComparer.Ordinal);
    }

    // The nearest build file above a source owns it; an assembly definition before a .csproj of the same folder. The
    // .csproj files in a Unity project's own folder are written by its editor from the assembly definitions.
    private void Place(string file)
    {
        foreach (var folder in Paths.Up(Paths.Folder(file)))
        {
            var definition = DefinitionIn(folder);
            if (definition is not null)
            {
                // A .csproj that lists its sources leaves out the files it does not list: they are not compiled.
                if (definition.Project is not null && !Compiles(definition, file)) return;
                At(definition.File, () => Describe(definition, folder)).Files.Add(file);
                return;
            }
            if (!IsUnityProject(folder)) continue;
            var name = PredefinedAssembly(file[(folder == "" ? 0 : folder.Length + 1)..]);
            At(folder + "|" + name, () => new SourceAssembly(name, folder, ProjectOf(file)) { Unity = true }).Files.Add(file);
            return;
        }
        var project = ProjectOf(file);
        At(project + "|loose", () => new SourceAssembly("Loose", project, project) { Unity = true }).Files.Add(file);
    }

    private SourceAssembly At(string key, Func<SourceAssembly> create)
    {
        if (!assemblies.TryGetValue(key, out var assembly)) assemblies[key] = assembly = create();
        return assembly;
    }

    /// <summary>Unity's own assemblies for code under no assembly definition, by its special folders.</summary>
    private static string PredefinedAssembly(string file)
    {
        var editor = ("/" + file).Contains("/Editor/");
        var first = FirstPass().IsMatch(file);
        return "Assembly-CSharp" + (editor ? "-Editor" : "") + (first ? "-firstpass" : "");
    }

    [GeneratedRegex("^Assets/(?:Plugins|Standard Assets|Pro Standard Assets)/")]
    private static partial Regex FirstPass();

    private Definition? DefinitionIn(string folder)
    {
        if (definitions.TryGetValue(folder, out var known)) return known;
        Definition? found = null;
        if (FilesIn(folder, ".asmdef").FirstOrDefault() is { } asmdef) found = ReadAsmdef(asmdef);
        else if (FilesIn(folder, ".asmref").FirstOrDefault() is { } asmref) found = Referenced(asmref);
        else if (!IsUnityProject(folder) && FilesIn(folder, ".csproj").FirstOrDefault() is { } project) found = ReadProject(project);
        return definitions[folder] = found;
    }

    private Definition? ReadAsmdef(string file) => ReadJson(file) is { } json ? new Definition(file, json, null) : null;

    private JsonElement? ReadJson(string file)
    {
        try
        {
            var options = new JsonDocumentOptions { AllowTrailingCommas = true, CommentHandling = JsonCommentHandling.Skip };
            var json = JsonDocument.Parse(File.ReadAllText(Absolute(file)), options).RootElement;
            return json.ValueKind == JsonValueKind.Object ? json : null;
        }
        catch (Exception error) when (error is JsonException or IOException)
        {
            diagnostics.Add($"{file}: not read: {error.Message}");
            return null;
        }
    }

    private readonly Dictionary<string, Definition> projectFiles = [];

    private Definition ReadProject(string file)
    {
        if (projectFiles.TryGetValue(file, out var known)) return known;
        XElement? root = null;
        try
        {
            root = XDocument.Parse(File.ReadAllText(Absolute(file))).Root;
        }
        catch (Exception error) when (error is XmlException or IOException)
        {
            diagnostics.Add($"{file}: not read: {error.Message}");
        }
        return projectFiles[file] = new Definition(file, null, root ?? new XElement("Project"));
    }

    /// <summary>The assembly definition an .asmref adds its folder to.</summary>
    private Definition? Referenced(string asmref)
    {
        var reference = ReadJson(asmref) is { } json ? Text(json, "reference") : "";
        return AsmdefNamed(reference, ProjectOf(asmref)) is { } asmdef ? ReadAsmdef(asmdef) : null;
    }

    private List<string>? allAsmdefs;

    /// <summary>Every assembly definition of the projects, hidden folders and build output aside.</summary>
    private List<string> AllAsmdefs()
    {
        if (allAsmdefs is not null) return allAsmdefs;
        allAsmdefs = [];
        var pending = new Stack<string>(projects.Count > 0 ? projects : [""]);
        var seen = new HashSet<string>();
        while (pending.TryPop(out var folder))
        {
            if (!seen.Add(folder) || !Directory.Exists(Absolute(folder))) continue;
            allAsmdefs.AddRange(FilesIn(folder, ".asmdef"));
            foreach (var child in Directory.EnumerateDirectories(Absolute(folder)).Select(path => Path.GetFileName(path)))
            {
                if (child.StartsWith('.') || child.EndsWith('~') || child is "Library" or "Temp" or "Logs" or "obj" or "bin" or "node_modules") continue;
                pending.Push(Paths.Join(folder, child));
            }
        }
        allAsmdefs.Sort(StringComparer.Ordinal);
        foreach (var asmdef in allAsmdefs)
        {
            var meta = Absolute(asmdef + ".meta");
            if (File.Exists(meta) && Guid().Match(File.ReadAllText(meta)) is { Success: true } match)
                definitionByGuid.TryAdd(match.Groups[1].Value, asmdef);
        }
        return allAsmdefs;
    }

    [GeneratedRegex(@"^guid:\s*(\w+)", RegexOptions.Multiline)]
    private static partial Regex Guid();

    /// <summary>The file of an assembly definition, from the name or `GUID:…` another one gives; its own project's first.</summary>
    private string? AsmdefNamed(string reference, string project)
    {
        var all = AllAsmdefs();
        if (reference.StartsWith("GUID:", StringComparison.OrdinalIgnoreCase)) return definitionByGuid.GetValueOrDefault(reference[5..]);
        names ??= all.ToLookup(file => ReadAsmdef(file)?.Asmdef is { } json ? Text(json, "name") : "");
        return names[reference].OrderBy(file => ProjectOf(file) == project ? 0 : 1).FirstOrDefault();
    }

    private ILookup<string, string>? names;

    private SourceAssembly Describe(Definition definition, string folder)
    {
        var project = ProjectOf(definition.File);
        if (definition.Asmdef is { } asmdef)
        {
            return new SourceAssembly(Text(asmdef, "name") is { Length: > 0 } name ? name : Paths.Stem(definition.File), Paths.Folder(definition.File), project)
            {
                Unity = true,
                AutoReferenced = !(asmdef.TryGetProperty("autoReferenced", out var auto) && auto.ValueKind == JsonValueKind.False),
                Test = Texts(asmdef, "defineConstraints").Contains("UNITY_INCLUDE_TESTS")
                    || Texts(asmdef, "optionalUnityReferences").Contains("TestAssemblies")
                    || Texts(asmdef, "precompiledReferences").Contains("nunit.framework.dll")
                    || Texts(asmdef, "references").Any(reference => reference is "UnityEngine.TestRunner" or "UnityEditor.TestRunner"),
            };
        }
        var layers = BuildFiles(definition);
        var assemblyName = Property(layers, "AssemblyName");
        var stem = Paths.Stem(definition.File);
        var assembly = new SourceAssembly(assemblyName is null || assemblyName.Contains("$(") ? stem : assemblyName, folder, project)
        {
            Test = TestName().IsMatch(stem) || Property(layers, "IsTestProject") is "true" or "True"
                || Includes(layers, "PackageReference").Any(package => TestPackage().IsMatch(package)),
        };
        if (Property(layers, "ImplicitUsings") is "enable" or "true") assembly.GlobalUsings.AddRange(ImplicitUsings);
        var sdk = definition.Project?.Attribute("Sdk")?.Value ?? "";
        if (assembly.GlobalUsings.Count > 0 && sdk.StartsWith("Microsoft.NET.Sdk.Web", StringComparison.Ordinal)) assembly.GlobalUsings.AddRange(WebUsings);
        assembly.GlobalUsings.AddRange(Includes(layers, "Using").Where(name => !name.Contains("$(")));
        assembly.Friends.UnionWith(Includes(layers, "InternalsVisibleTo").Select(name => name.Replace("$(AssemblyName)", assembly.Name).Replace("$(MSBuildProjectName)", stem)));
        return assembly;
    }

    private static readonly string[] ImplicitUsings =
        ["System", "System.Collections.Generic", "System.IO", "System.Linq", "System.Net.Http", "System.Threading", "System.Threading.Tasks"];

    private static readonly string[] WebUsings =
        ["System.Net.Http.Json", "Microsoft.AspNetCore.Builder", "Microsoft.AspNetCore.Hosting", "Microsoft.AspNetCore.Http",
            "Microsoft.AspNetCore.Routing", "Microsoft.Extensions.Configuration", "Microsoft.Extensions.DependencyInjection",
            "Microsoft.Extensions.Hosting", "Microsoft.Extensions.Logging"];

    [GeneratedRegex(@"(?:^|[._-])(?:\w*Tests?|tests?|Benchmarks?|benchmarks?)$")]
    private static partial Regex TestName();

    [GeneratedRegex(@"^(?:Microsoft\.NET\.Test\.Sdk|xunit(?:\..*)?|NUnit|MSTest(?:\..*)?|TUnit|BenchmarkDotNet)$", RegexOptions.IgnoreCase)]
    private static partial Regex TestPackage();

    /// <summary>The project file, then each Directory.Build.props above it: the nearest one that sets a value wins.</summary>
    private List<Layer> BuildFiles(Definition definition)
    {
        var folder = Paths.Folder(definition.File);
        var layers = new List<Layer> { new(definition.Project!, folder) };
        foreach (var above in Paths.Up(folder))
        {
            var props = Paths.Join(above, "Directory.Build.props");
            if (File.Exists(Absolute(props))) layers.Add(new Layer(ReadProject(props).Project!, above));
        }
        return layers;
    }

    private static string? Property(IEnumerable<Layer> layers, string name) => layers.Select(layer => Property(layer, name)).FirstOrDefault(value => value is not null);

    private static string? Property(Layer layer, string name) =>
        layer.Root.Descendants().LastOrDefault(element => element.Name.LocalName == name)?.Value.Trim() is { Length: > 0 } value ? value : null;

    /// <summary>
    /// The paths a project file gives in its items of a kind, relative to the repository, with the properties in them filled in. One that
    /// names a property the build files do not set, or that leads out of the repository, is left out.
    /// </summary>
    private List<string> PathsIn(Definition definition, string item, string attribute = "Include")
    {
        var layers = BuildFiles(definition);
        return Listed([layers[0]], item, attribute).Select(written => Expand(written, layers[0], layers, 0)).OfType<string>().SelectMany(Split)
            .Select(path => Path.GetFullPath(Path.Combine(Absolute(layers[0].Folder), path.Replace('\\', '/'))))
            .Select(path => Paths.Normal(Path.GetRelativePath(root, path))).Where(path => !Paths.Within(path, "..")).ToList();
    }

    /// <summary>A text of a build file with its `$(Name)`s filled in; null when one of them is not known.</summary>
    private string? Expand(string text, Layer layer, List<Layer> layers, int depth)
    {
        var known = depth < 8;
        var filled = !known ? text : PropertyUse().Replace(text, use =>
        {
            var name = use.Groups[1].Value;
            var value = name switch
            {
                "MSBuildThisFileDirectory" => Absolute(layer.Folder) + "/",
                "MSBuildProjectDirectory" or "ProjectDir" => Absolute(layers[0].Folder) + "/",
                "SolutionDir" => Paths.Up(layers[0].Folder).FirstOrDefault(folder => FilesIn(folder, ".sln").Concat(FilesIn(folder, ".slnx")).Any()) is { } folder
                    ? Absolute(folder) + "/" : null,
                _ => layers.Where(above => Property(above, name) is not null).Select(above => Expand(Property(above, name)!, above, layers, depth + 1)).FirstOrDefault(),
            };
            known &= value is not null;
            return value ?? "";
        });
        return known && !filled.Contains("$(") ? filled : null;
    }

    [GeneratedRegex(@"\$\((\w+)\)")]
    private static partial Regex PropertyUse();

    private readonly Dictionary<string, Func<string, bool>> compiled = [];

    /// <summary>Whether a .csproj compiles a file of its folder: by default all, else what its Compile items include, less what they remove.</summary>
    private bool Compiles(Definition project, string file)
    {
        if (!compiled.TryGetValue(project.File, out var compiles))
        {
            var listed = project.Project!.Descendants().Any(element => element.Name.LocalName == "EnableDefaultCompileItems" &&
                string.Equals(element.Value.Trim(), "false", StringComparison.OrdinalIgnoreCase));
            var included = listed ? PathsIn(project, "Compile").Select(Glob).ToList() : [];
            var removed = PathsIn(project, "Compile", "Remove").Select(Glob).ToList();
            compiled[project.File] = compiles = path => (!listed || included.Any(glob => glob.IsMatch(path))) && !removed.Any(glob => glob.IsMatch(path));
        }
        return compiles(file);
    }

    /// <summary>An MSBuild file pattern as a regular expression: `**` any folders, `*` and `?` within a name.</summary>
    private static Regex Glob(string pattern)
    {
        var text = Regex.Escape(pattern)
            .Replace(@"\*\*/", "(?:.*/)?").Replace(@"\*\*", ".*").Replace(@"\*", "[^/]*").Replace(@"\?", "[^/]");
        return new Regex("^" + text + "$", RegexOptions.IgnoreCase | RegexOptions.CultureInvariant);
    }

    private static IEnumerable<string> Includes(IEnumerable<Layer> layers, string item) => Listed(layers, item, "Include").SelectMany(Split);

    private static IEnumerable<string> Listed(IEnumerable<Layer> layers, string item, string attribute) => layers
        .SelectMany(layer => layer.Root.Descendants().Where(element => element.Name.LocalName == item))
        .Select(element => element.Attribute(attribute)?.Value ?? "");

    private static string[] Split(string list) => list.Split(';', StringSplitOptions.RemoveEmptyEntries | StringSplitOptions.TrimEntries);

    private void Link(string key, SourceAssembly assembly)
    {
        var definition = definitions.Values.FirstOrDefault(definition => definition?.File == key);
        if (definition?.Asmdef is { } asmdef)
        {
            foreach (var reference in Texts(asmdef, "references"))
                if (AsmdefNamed(reference, assembly.Project) is { } file && assemblies.TryGetValue(file, out var target)) Refer(assembly, target);
        }
        else if (definition?.Project is not null)
        {
            foreach (var target in PathsIn(definition, "ProjectReference")) LinkProject(assembly, target, []);
            foreach (var owner in AlsoBuilt(definition)) Befriend(assembly, owner);
        }
        else if (assembly.Unity)
        {
            // A predefined assembly sees the assembly definitions that are referenced automatically (not tests), and
            // the predefined ones Unity builds it after.
            foreach (var other in assemblies.Values.Where(other => other.Unity && other != assembly && other.Name != "Loose"))
            {
                var predefined = other.Name.StartsWith("Assembly-CSharp", StringComparison.Ordinal);
                if (predefined ? other.Project == assembly.Project && Sees(assembly.Name, other.Name)
                        : other.AutoReferenced && !other.Test && (!IsUnityProject(other.Project) || other.Project == assembly.Project))
                    Refer(assembly, other);
            }
        }
    }

    [GeneratedRegex(@"(?:^|/)[^/]*[*?].*$")]
    private static partial Regex Wildcard();

    /// <summary>
    /// Which of Unity's predefined assemblies sees which: the firstpass ones are built first, and code for the editor
    /// sees the game's code, never the other way round.
    /// </summary>
    private static bool Sees(string from, string to) => (from, to) switch
    {
        ("Assembly-CSharp-Editor-firstpass", "Assembly-CSharp-firstpass") => true,
        ("Assembly-CSharp", "Assembly-CSharp-firstpass") => true,
        ("Assembly-CSharp-Editor", "Assembly-CSharp-firstpass" or "Assembly-CSharp-Editor-firstpass" or "Assembly-CSharp") => true,
        _ => false,
    };

    private static void Refer(SourceAssembly from, SourceAssembly to)
    {
        if (from != to) from.References.Add(to);
    }

    private static void Befriend(SourceAssembly from, SourceAssembly to)
    {
        if (from == to) return;
        Refer(from, to);
        to.Friends.Add(from.Name);
    }

    /// <summary>
    /// The assemblies whose sources a project builds again as its own: those of the files it compiles in from other folders, and the assembly
    /// definitions inside its folder, built outside Unity too.
    /// </summary>
    private List<SourceAssembly> AlsoBuilt(Definition project)
    {
        var folder = Paths.Folder(project.File);
        var elsewhere = PathsIn(project, "Compile").Select(pattern => Wildcard().Replace(pattern, "")).Where(path => !Paths.Within(path, folder)).ToList();
        return assemblies.Where(pair => pair.Key.EndsWith(".asmdef", StringComparison.OrdinalIgnoreCase) && Paths.Within(pair.Key, folder)
            || elsewhere.Any(path => pair.Value.Files.Any(file => Paths.Within(file, path)))).Select(pair => pair.Value).ToList();
    }

    private void LinkProject(SourceAssembly from, string target, HashSet<string> passed)
    {
        if (!passed.Add(target)) return;
        if (assemblies.TryGetValue(target, out var assembly)) Refer(from, assembly);
        // One of those Unity writes may not be here: git does not keep them. The assembly definitions are.
        var definition = File.Exists(Absolute(target)) ? ReadProject(target) : new Definition(target, null, new XElement("Project"));
        var friends = Describe(definition, Paths.Folder(target)).Friends;
        foreach (var built in AlsoBuilt(definition))
        {
            Refer(from, built);
            built.Friends.UnionWith(friends);
        }
        // A project with no sources of its own makes no assembly here to pass on what it refers to.
        if (assembly is null)
            foreach (var next in PathsIn(definition, "ProjectReference")) LinkProject(from, next, passed);
    }

    /// <summary>The assemblies in build order, each with everything its references reach, as the build passes it on.</summary>
    private List<SourceAssembly> Ordered()
    {
        var ordered = new List<SourceAssembly>();
        var done = new HashSet<SourceAssembly>();
        var open = new HashSet<SourceAssembly>();
        foreach (var (_, assembly) in assemblies.OrderBy(pair => pair.Key, StringComparer.Ordinal)) Visit(assembly);
        return ordered;

        void Visit(SourceAssembly assembly)
        {
            if (done.Contains(assembly) || !open.Add(assembly)) return;
            foreach (var reference in assembly.References.OrderBy(reference => reference.Name, StringComparer.Ordinal).ToList())
            {
                if (open.Contains(reference) && !done.Contains(reference))
                {
                    // No build accepts a ring; the code is still read, without this reference.
                    assembly.References.Remove(reference);
                    diagnostics.Add($"{assembly.Name} and {reference.Name} reference each other: one direction is not resolved");
                    continue;
                }
                Visit(reference);
                assembly.References.UnionWith(reference.References);
            }
            done.Add(assembly);
            ordered.Add(assembly);
        }
    }

    private static string Text(JsonElement json, string name) =>
        json.TryGetProperty(name, out var value) && value.ValueKind == JsonValueKind.String ? value.GetString()! : "";

    private static IEnumerable<string> Texts(JsonElement json, string name) =>
        json.TryGetProperty(name, out var list) && list.ValueKind == JsonValueKind.Array
            ? list.EnumerateArray().Where(value => value.ValueKind == JsonValueKind.String).Select(value => value.GetString()!) : [];
}
