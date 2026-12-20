namespace Demo.Core;

public static class Events
{
    public const string ReadyEvent = "worker:ready";

    public static void Announce(Action<string> send) => send("worker:ready");
}
