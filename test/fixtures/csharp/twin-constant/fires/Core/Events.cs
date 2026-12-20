namespace Demo.Core;

public static class Events
{
    /// <summary>The event the window listens for once the worker has started.</summary>
    public const string ReadyEvent = "worker:ready";

    public static readonly string QueueName = "jobs-default";
}
