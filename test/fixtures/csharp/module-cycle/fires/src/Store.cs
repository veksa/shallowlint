namespace Demo;

// A static initializer runs when the type is first used: an eager edge.
public static class Store
{
    public static readonly int Size = Cache.Make() + 1;
}
