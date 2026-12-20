namespace Demo;

public static class Cache
{
    public static readonly int Limit = Store.Size * 2;

    public static int Make() => 4;
}
