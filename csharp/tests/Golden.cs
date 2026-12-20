using System.Text.Json;
using System.Text.RegularExpressions;
using Shallowlint.CSharp;

// Golden models: each case under test/fixtures/csharp — `model` and every `<rule>/<side>` with a project — is read and
// its model compared with `<case>.golden.json` beside it. The Go rule tests read the same files. To record them
// again: `SHALLOWLINT_UPDATE=1 dotnet run --project csharp/tests`.
var fixtures = Path.GetFullPath(Path.Combine(AppContext.BaseDirectory, "../../../../../test/fixtures/csharp"));
var update = Environment.GetEnvironmentVariable("SHALLOWLINT_UPDATE") == "1";
var failed = 0;
foreach (var @case in Cases(fixtures))
{
    var golden = @case + ".golden.json";
    var got = ModelOf(@case);
    var name = Path.GetRelativePath(fixtures, @case).Replace('\\', '/');
    if (update)
    {
        File.WriteAllText(golden, got);
        Console.WriteLine($"recorded {name}");
    }
    else if (!File.Exists(golden) || File.ReadAllText(golden) != got)
    {
        failed++;
        Console.Error.WriteLine($"FAIL {name}: the model differs from {Path.GetFileName(golden)}");
    }
    else
    {
        Console.WriteLine($"ok {name}");
    }
}
return failed == 0 ? 0 : 1;

// `model`, and each `<rule>/<side>` with a project in it: a scanned rule's case (duplicate-code) has none.
static IEnumerable<string> Cases(string fixtures)
{
    foreach (var child in Directory.GetDirectories(fixtures).Order(StringComparer.Ordinal))
    {
        if (Path.GetFileName(child) == "model")
        {
            yield return child;
            continue;
        }
        foreach (var side in Directory.GetDirectories(child).Order(StringComparer.Ordinal))
            if (Files(side).Any(file => file.EndsWith(".csproj", StringComparison.Ordinal) || file.EndsWith("ProjectSettings/ProjectVersion.txt", StringComparison.Ordinal)))
                yield return side;
    }
}

// The files of a case relative to it, as git lists them.
static List<string> Files(string root) => Directory.GetFiles(root, "*", SearchOption.AllDirectories)
    .Select(file => Path.GetRelativePath(root, file).Replace('\\', '/'))
    .Where(file => !file.Split('/').Any(part => part is "bin" or "obj")).Order(StringComparer.Ordinal).ToList();

// The projects as shallowlint finds them: the folder of a .csproj or of a Unity project's version file that is the
// nearest one above a source file; the .csproj files of a Unity project's folder make none.
static List<string> Projects(List<string> files)
{
    var unity = files.Where(file => file.EndsWith("ProjectSettings/ProjectVersion.txt", StringComparison.Ordinal))
        .Select(file => Folder(Folder(file))).ToHashSet();
    var markers = files.Where(file => file.EndsWith(".csproj", StringComparison.Ordinal)).Select(Folder)
        .Where(folder => !unity.Contains(folder)).Concat(unity).ToHashSet();
    return files.Where(file => file.EndsWith(".cs", StringComparison.Ordinal))
        .Select(file => markers.Where(marker => marker == "" || file.StartsWith(marker + "/", StringComparison.Ordinal)).MaxBy(marker => marker.Length))
        .OfType<string>().Distinct().Order(StringComparer.Ordinal).ToList();
}

static string Folder(string file) => file.Contains('/') ? file[..file.LastIndexOf('/')] : "";

// The model of a case, indented, with the frontend's version written as 0.0.0: a release bumps the version, not the
// goldens.
static string ModelOf(string root)
{
    var files = Files(root);
    var model = Frontend.Read(root, Projects(files), files.Where(file => file.EndsWith(".cs", StringComparison.Ordinal)).ToList(), null);
    using var raw = new MemoryStream();
    model.Write(raw, "shallowlint-csharp 0.0.0");
    using var document = JsonDocument.Parse(raw.ToArray());
    using var pretty = new MemoryStream();
    using (var writer = new Utf8JsonWriter(pretty, new JsonWriterOptions { Indented = true, Encoder = System.Text.Encodings.Web.JavaScriptEncoder.UnsafeRelaxedJsonEscaping }))
        document.WriteTo(writer);
    return Regex.Replace(System.Text.Encoding.UTF8.GetString(pretty.ToArray()), "\r\n", "\n") + "\n";
}
