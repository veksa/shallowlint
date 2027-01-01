namespace Demo.A;

public static class A
{
    public static int Run()
    {
        State.State.Counter = 2;
        State.State.Hooks.Add("a");
        State.State.Clock = () => DateTime.MinValue;
        State.State.Names.Add("a");
        return 0;
    }
}
