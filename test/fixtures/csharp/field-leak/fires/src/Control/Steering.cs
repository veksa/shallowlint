using Demo.Engine;

namespace Demo.Control;

public static class Steering
{
    public static void Steer(Engine.Engine engine, Gauge gauge, Account account)
    {
        engine.Speed = 3;
        engine.Load = 2;
        gauge.Level += 1;
        account.Payments.Add(5);
    }

    /// <summary>`Load` is open to the assembly only: reading it from several modules makes it an interface nobody designed.</summary>
    public static int Watch(Engine.Engine engine) => engine.Load + engine.Load + engine.Speed;

    public static void Swap(Engine.Engine engine, Gauge gauge) => (engine.Speed, gauge.Level) = (gauge.Level, engine.Speed);
}
