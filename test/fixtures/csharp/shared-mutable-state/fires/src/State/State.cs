namespace Demo.State;

// Globals the rest of the code changes and reads behind each other's backs.
public static class State
{
    public static int Counter;
    public static readonly List<string> Hooks = new();
    public static Func<DateTime> Clock { get; set; } = () => DateTime.UtcNow;
    public const int Limit = 3;

    public static void Bump() => Counter++;
}
