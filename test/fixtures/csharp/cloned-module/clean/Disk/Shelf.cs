namespace Demo.Disk;

/// <summary>Keeps entries as files in a folder.</summary>
public class Shelf(string folder)
{
    public string? ReadEntry(string key)
    {
        var file = Path.Combine(folder, key);
        return File.Exists(file) ? File.ReadAllText(file) : null;
    }

    public void WriteEntry(string key, string value)
    {
        Directory.CreateDirectory(folder);
        File.WriteAllText(Path.Combine(folder, key), value);
    }

    public List<string> ListEntries(string prefix) =>
        Directory.Exists(folder) ? Directory.GetFiles(folder, prefix + "*").Select(Path.GetFileName).OfType<string>().ToList() : new();
}
