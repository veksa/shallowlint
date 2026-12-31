using System.Runtime.CompilerServices;

namespace Demo;

/// <summary>Started by the runtime in one of the builds: the attribute is in a branch the first one leaves out.</summary>
public static class Warmup
{
    public static bool Done { get; private set; }

#if !DEBUG
    [ModuleInitializer]
#endif
    internal static void Begin() => Done = true;
}
