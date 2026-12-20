namespace Demo.Memory;

/// <summary>Keeps entries in a map, up to a limit.</summary>
public class Shelf(int limit)
{
    readonly SortedDictionary<string, string> entries = new();

    public string? ReadEntry(string key) => entries.TryGetValue(key, out var value) && value.Length > 0 ? value : null;

    public void WriteEntry(string key, string value)
    {
        entries[key] = value;
        while (entries.Count > limit)
        {
            entries.Remove(entries.Keys.First());
        }
    }

    public List<string> ListEntries(string prefix) => entries.Keys.Where(key => key.StartsWith(prefix)).ToList();
}
