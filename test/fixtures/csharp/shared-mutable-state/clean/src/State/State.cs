namespace Demo.State;

// State its own type keeps: others reach it only through methods.
public static class State
{
    static int counter;
    static readonly List<string> seen = new();

    public static void Bump()
    {
        counter++;
        seen.Add("bump");
    }

    public static int Count() => counter + seen.Count;

    // Values nothing changes once they are built.
    public const int Limit = 3;
    public static readonly string Name = "demo";
}
