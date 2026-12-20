using System.Diagnostics;

namespace Demo.Mailer;

public class Child
{
    public int Pid { get; init; }
    public List<string> Output { get; } = new();
}

public class Manager
{
    const string PidFile = "/var/run/mailer.pid";
    Child? current;

    /// <summary>Ends the processes a crashed run left behind.</summary>
    public int KillOrphans(IEnumerable<(int Pid, string Command)> running)
    {
        var killed = 0;
        foreach (var (pid, command) in running)
        {
            if (command.Contains("mailer") && current?.Pid != pid)
            {
                Signal(pid, "KILL");
                killed++;
                Console.WriteLine($"mailer: killed an orphan {pid}");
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
        var all = new List<string> { "--port", "7002" };
        all.AddRange(args);
        var started = Spawn("mailer", all) ?? throw new InvalidOperationException("mailer did not start");
        File.WriteAllText(PidFile, started.Pid.ToString());
        var pid = started.Pid;
        Console.WriteLine($"mailer started {pid}");
        current = started;
        return pid;
    }

    public bool WaitReady(int attempts)
    {
        for (var attempt = 0; attempt < attempts; attempt++)
        {
            if (Status("http://127.0.0.1:7002/health") == 200)
            {
                return true;
            }
            if (attempt > 10)
            {
                break;
            }
            Thread.Sleep(500 * (attempt + 1));
        }
        Console.WriteLine("mailer did not get ready");
        return false;
    }

    public void StopService()
    {
        if (current is not { } child)
        {
            return;
        }
        // Lets the service finish its work before it is killed.
        Signal(child.Pid, "TERM");
        Thread.Sleep(1000);
        Signal(child.Pid, "KILL");
        File.Delete(PidFile);
        current = null;
        Console.WriteLine($"mailer stopped {child.Pid}");
    }

    public List<string> TailLog(int lines)
    {
        if (current is not { } child)
        {
            return new List<string>();
        }
        Console.WriteLine($"mailer: tail of {lines}");
        var output = child.Output.Where(line => line.Trim().Length > 0).ToList();
        return output.Skip(Math.Max(0, output.Count - lines)).ToList();
    }

    static Child? Spawn(string command, List<string> args) => null;

    static void Signal(int pid, string name) { }

    static int Status(string url) => 200;
}
