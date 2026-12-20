namespace Shallowlint.CSharp;

/// <summary>Paths relative to the repository's root, with / separators; "" is the root itself.</summary>
public static class Paths
{
    public static string Normal(string path)
    {
        var parts = new List<string>();
        foreach (var part in path.Replace('\\', '/').Split('/'))
        {
            if (part is "" or ".") continue;
            if (part == ".." && parts.Count > 0 && parts[^1] != "..") parts.RemoveAt(parts.Count - 1);
            else parts.Add(part);
        }
        return string.Join('/', parts);
    }

    public static string Join(string folder, string path) => Normal(folder + "/" + path);

    public static string Folder(string path)
    {
        var cut = path.LastIndexOf('/');
        return cut < 0 ? "" : path[..cut];
    }

    public static string Name(string path) => path[(path.LastIndexOf('/') + 1)..];

    /// <summary>The file's name without its extension.</summary>
    public static string Stem(string path) => Path.GetFileNameWithoutExtension(Name(path));

    public static bool Within(string path, string folder) =>
        folder == "" || path == folder || path.StartsWith(folder + "/", StringComparison.Ordinal);

    /// <summary>The folder and every folder above it, up to the root.</summary>
    public static IEnumerable<string> Up(string folder)
    {
        while (folder != "")
        {
            yield return folder;
            folder = Folder(folder);
        }
        yield return "";
    }
}
