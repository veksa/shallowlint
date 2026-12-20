namespace Demo.A;

public static class A
{
    public static int Run()
    {
        State.State.Bump();
        return State.State.Count() + State.State.Limit;
    }
}
