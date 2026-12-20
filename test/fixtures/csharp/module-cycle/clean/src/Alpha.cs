namespace Demo;

public class AlphaConfig
{
    public int Scale { get; init; }
}

public static class Alpha
{
    public static int Default() => Beta.Base + 1;
}
