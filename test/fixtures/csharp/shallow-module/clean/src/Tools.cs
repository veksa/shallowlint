namespace Demo;

public static class Tools
{
    public static string Parse(string text) => text.Trim();
    public static string Format(int value) => value.ToString();
    public static int Load(string name) => name.Length;
    public static bool Save(string name) => name.Length > 0;
}

// Data shapes and enums are what the caller passes in and gets back: knowing them is knowing the data.
public record Request(string Name);

public record Reply(int Size);

public struct Options
{
    public bool Verbose;
}

public enum Level { Low, High }

public enum Mode { Read, Write }
