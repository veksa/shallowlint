namespace Demo.A;

public static class A
{
    public static int Run()
    {
        State.State.Bump();
        State.State.Open("a");
        return State.State.Count() + State.State.Limit;
    }
}
