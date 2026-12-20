namespace Demo;

public static class Beta
{
    // A constant is copied in where it is read: no edge at run time.
    public const int Base = 1;

    // A type in a signature is no edge for the cycle: only values are.
    public static int Scaled(AlphaConfig config) => Base;
}
