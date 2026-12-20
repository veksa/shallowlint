namespace Demo.Jobs;

public static class Run
{
    public static string Cache() => (Environment.GetEnvironmentVariable("HOME") ?? "") + "/.cache";
}
