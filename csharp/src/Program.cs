using System.Diagnostics;
using System.Reflection;

namespace Shallowlint.CSharp;

public static class Program
{
    private const string Usage =
        "usage: shallowlint-csharp --root <dir> --project <dir>... --files-from -\n" +
        "  Prints the model of the C# and Unity projects in the given folders (relative to the root) as JSON on stdout.\n" +
        "  --files-from -           the source files, relative to the root, one per line on stdin\n" +
        "  --classpath-file <file>  assemblies (.dll, or folders of them) to resolve names into, one per line\n" +
        "  --tests                  accepted for the protocol: test projects are always read, and marked";

    public static string Version { get; } = "shallowlint-csharp " +
        (typeof(Program).Assembly.GetCustomAttribute<AssemblyInformationalVersionAttribute>()?.InformationalVersion ?? "0.0.0");

    public static int Main(string[] args)
    {
        if (Signals.Restart(args) is { } code) return code;
        string? root = null, filesFrom = null, classpath = null;
        var projects = new List<string>();
        for (var i = 0; i < args.Length; i++)
        {
            switch (args[i])
            {
                case "--version":
                    Console.WriteLine(Version);
                    return 0;
                case "-h" or "--help":
                    Console.WriteLine(Usage);
                    return 0;
                case "--tests":
                    continue;
            }
            if (i + 1 == args.Length) return Fail($"{args[i]} needs a value");
            var value = args[i + 1];
            switch (args[i++])
            {
                case "--root": root = value; break;
                case "--project": projects.Add(Paths.Normal(value)); break;
                case "--files-from": filesFrom = value; break;
                case "--classpath-file": classpath = value; break;
                default: return Fail($"unknown argument {args[i - 1]}");
            }
        }
        if (root is null) return Fail("--root is required");
        if (filesFrom is null) return Fail("--files-from is required");
        var started = Stopwatch.StartNew();
        try
        {
            var list = filesFrom == "-" ? Console.In.ReadToEnd() : File.ReadAllText(filesFrom);
            var files = list.Split('\n').Select(line => line.Trim()).Where(line => line.Length > 0).Select(Paths.Normal).ToList();
            var model = Frontend.Read(Path.GetFullPath(root), projects, files, classpath);
            using var output = Console.OpenStandardOutput();
            model.Write(output, Version);
            Console.Error.WriteLine($"shallowlint-csharp: {files.Count} files, {model.Items.Count} items, " +
                $"{model.References.Count} references in {started.ElapsedMilliseconds} ms");
            return 0;
        }
        catch (IOException error)
        {
            Console.Error.WriteLine($"shallowlint-csharp: {error.Message}");
            return 1;
        }
    }

    private static int Fail(string message)
    {
        Console.Error.WriteLine($"shallowlint-csharp: {message}\n{Usage}");
        return 2;
    }
}
