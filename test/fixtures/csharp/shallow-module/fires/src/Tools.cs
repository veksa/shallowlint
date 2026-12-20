namespace Demo;

public static class Tools
{
    public static string Parse(string text) => text.Trim();
    public static string Format(int value) => value.ToString();
    public static int Load(string name) => name.Length;
    public static bool Save(string name) => name.Length > 0;
    public static string Open(string name) => name.ToUpperInvariant();
    public static string Close(string name) => name.ToLowerInvariant();
    public static string Lock(string name) => new string(name.Reverse().ToArray());
    public static char? Unlock(string name) => name.Length > 0 ? name[0] : null;
}
