using System.Diagnostics;

namespace Demo.Indexer;

public class Child
{
    public int Pid { get; init; }
    public List<string> Output { get; } = new();
}

public class Manager
{
    const string PidFile = "/var/run/indexer.pid";
    Child? current;

    /// <summary>Ends the processes a crashed run left behind.</summary>
    public int KillOrphans(IEnumerable<(int Pid, string Command)> running)
    {
        var killed = 0;
        foreach (var (pid, command) in running)
        {
            if (command.Contains("indexer") && current?.Pid != pid)
            {
                Signal(pid, "KILL");
                killed++;
            }
        }
        if (File.Exists(PidFile) && new FileInfo(PidFile).Length > 0)
        {
            File.Delete(PidFile);
        }
        return killed;
    }

    public int StartService(IEnumerable<string> args)
    {
        KillOrphans(Array.Empty<(int, string)>());
        var all = new List<string> { "--port", "7001" };
        all.AddRange(args);
        var started = Spawn("indexer", all) ?? throw new InvalidOperationException("indexer did not start");
        File.WriteAllText(PidFile, started.Pid.ToString());
        var pid = started.Pid;
        current = started;
        return pid;
    }

    public bool WaitReady(int attempts)
    {
        for (var attempt = 0; attempt < attempts; attempt++)
        {
            if (Status("http://127.0.0.1:7001/health") == 200)
            {
                return true;
            }
            Thread.Sleep(250 * (attempt + 1));
        }
        Console.WriteLine("indexer did not get ready");
        return false;
    }

    public void StopService()
    {
        if (current is not { } child)
        {
            return;
        }
        Signal(child.Pid, "KILL");
        File.Delete(PidFile);
        current = null;
        Console.WriteLine($"indexer stopped {child.Pid}");
    }

    public List<string> TailLog(int lines)
    {
        if (current is not { } child)
        {
            return new List<string>();
        }
        var output = child.Output.Where(line => line.Trim().Length > 0).ToList();
        return output.Skip(Math.Max(0, output.Count - lines)).ToList();
    }

    static Child? Spawn(string command, List<string> args) => null;

    static void Signal(int pid, string name) { }

    static int Status(string url) => 200;
}
