namespace Demo.B;

public static class B
{
    public static int Run() => State.State.Counter + State.State.Hooks.Count + State.State.Names.Count + State.State.Clock().Second + State.State.Limit;
}
