namespace Demo.B;

public static class B
{
    public static void Tell() => State.State.Here?.Tell();

    public static int Run() => State.State.IsOpen ? State.State.Count() + State.State.Name.Length + (State.State.Last?.Times ?? 0) + State.State.Told.Times + State.State.Names.Count : 0;
}
