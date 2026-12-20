namespace Demo.Core;

public static class App
{
    // Written again instead of used from Events.
    public static void Announce(Action<string> send) => send("jobs-default");
}
