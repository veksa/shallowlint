using Demo.Engine;

namespace Demo.Control;

public static class Steering
{
    public static int Steer(Engine.Engine engine, Point point)
    {
        engine.SetSpeed(3);
        var settings = new Settings { Verbose = true };
        settings.Level = 2;
        var copy = point;
        copy.Y = 2;
        point.X = 1;
        return point.X + copy.Y + settings.Level;
    }

    public static Badge Rename(Badge badge) => badge with { Name = "panel" };

    public static int Channel(Port port) => port.Handle + port.Handle + port.Opened;

    public static Reporter Reporter() => new() { Format = value => $"#{value}" };
}
