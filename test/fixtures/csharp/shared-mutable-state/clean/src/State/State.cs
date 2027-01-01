namespace Demo.State;

public sealed record Report(string Name, int Times);

// State its own type keeps: others reach it only through methods.
public sealed class State
{
    static int counter;
    static readonly List<string> seen = new();

    public static void Bump()
    {
        counter++;
        seen.Add("bump");
    }

    public static int Count() => counter + seen.Count;

    // Answers of the type: only it sets them.
    public static bool IsOpen { get; private set; }
    public static State? Here { get; private set; }
    public static (string Name, int Times)? Last { get; private set; }
    public static Report Told { get; private set; } = new("", 0);
    public static IReadOnlyList<string> Names { get; private set; } = [];

    public static void Open(string name) => (IsOpen, Here, Last, Told, Names) = (true, new State(), (name, 1), new Report(name, 1), [name]);

    public void Tell() => Bump();

    // Values nothing changes once they are built.
    public const int Limit = 3;
    public static readonly string Name = "demo";
}
