using System.Runtime.InteropServices;

namespace Shallowlint.CSharp;

/// <summary>
/// On macOS a process keeps the flags of the signal handlers its parent had, while exec resets the handlers
/// themselves: a child of a Go program (shallowlint is one) starts with every signal at its default action but marked
/// SA_SIGINFO. The .NET runtime takes that for a handler to chain to and, when it stops threads for a collection,
/// calls address zero. So a process started that way starts itself again with clean signal actions, before the
/// runtime is used for anything else, and passes on its exit code.
/// </summary>
internal static partial class Signals
{
    private const int SigAlarm = 14;
    private const int SaSigInfo = 0x40;
    private const short SpawnSetSignalDefault = 0x04;
    private const string Clean = "SHALLOWLINT_CSHARP_CLEAN_SIGNALS";

    [StructLayout(LayoutKind.Sequential)]
    private struct SignalAction
    {
        public nint Handler;
        public uint Mask;
        public int Flags;
    }

    [DllImport("libc", EntryPoint = "sigaction")]
    private static extern int Action(int signal, nint act, out SignalAction old);

    [DllImport("libc", EntryPoint = "posix_spawnattr_init")]
    private static extern int AttributesInit(out nint attributes);

    [DllImport("libc", EntryPoint = "posix_spawnattr_destroy")]
    private static extern int AttributesDestroy(ref nint attributes);

    [DllImport("libc", EntryPoint = "posix_spawnattr_setsigdefault")]
    private static extern int SetSignalDefault(ref nint attributes, ref uint signals);

    [DllImport("libc", EntryPoint = "posix_spawnattr_setflags")]
    private static extern int SetFlags(ref nint attributes, short flags);

    [DllImport("libc", EntryPoint = "posix_spawn")]
    private static extern int Spawn(out int pid, string path, nint fileActions, ref nint attributes, nint[] argv, nint[] envp);

    [DllImport("libc", EntryPoint = "waitpid", SetLastError = true)]
    private static extern int Wait(int pid, out int status, int options);

    /// <summary>The exit code of this program run again with clean signal actions, or null when they already are.</summary>
    public static int? Restart(string[] args)
    {
        if (!OperatingSystem.IsMacOS() || Environment.GetEnvironmentVariable(Clean) is not null) return null;
        // SIGALRM is one the runtime leaves alone: its flags are what the parent left.
        if (Action(SigAlarm, 0, out var alarm) != 0 || alarm.Handler != 0 || (alarm.Flags & SaSigInfo) == 0) return null;
        var path = Environment.ProcessPath;
        if (path is null) return null;
        var strings = new List<nint>();
        try
        {
            nint[] Terminated(IEnumerable<string> values)
            {
                var pointers = values.Select(Marshal.StringToCoTaskMemUTF8).ToList();
                strings.AddRange(pointers);
                return [.. pointers, 0];
            }
            var argv = Terminated([path, .. args]);
            var variables = Environment.GetEnvironmentVariables();
            var envp = Terminated(variables.Keys.Cast<string>().Order(StringComparer.Ordinal)
                .Select(key => $"{key}={variables[key]}").Append($"{Clean}=1"));
            if (AttributesInit(out var attributes) != 0) return null;
            try
            {
                var all = uint.MaxValue;
                SetSignalDefault(ref attributes, ref all);
                SetFlags(ref attributes, SpawnSetSignalDefault);
                if (Spawn(out var pid, path, 0, ref attributes, argv, envp) != 0) return null;
                int status;
                int waited;
                while ((waited = Wait(pid, out status, 0)) < 0 && Marshal.GetLastPInvokeError() == 4) { }
                // The child's status is unknown (SIGCHLD ignored, say): a failure, never a success.
                if (waited < 0) return 70;
                var signal = status & 0x7f;
                return signal == 0 ? (status >> 8) & 0xff : 128 + signal;
            }
            finally
            {
                AttributesDestroy(ref attributes);
            }
        }
        finally
        {
            foreach (var pointer in strings) Marshal.FreeCoTaskMem(pointer);
        }
    }
}
