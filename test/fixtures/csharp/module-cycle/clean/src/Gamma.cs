namespace Demo;

public enum Timing { Early, Late }

public static class Gamma
{
    // Built when the class is first used: an edge to Delta at load time.
    public static readonly Delta First = new(Timing.Early);
}
