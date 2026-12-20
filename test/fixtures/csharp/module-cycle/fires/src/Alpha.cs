namespace Demo;

// C# runs no file's code when it loads: a cycle through method bodies is lazy, a warning.
public static class Alpha
{
    public static int Default() => Beta.Base + 1;
}
