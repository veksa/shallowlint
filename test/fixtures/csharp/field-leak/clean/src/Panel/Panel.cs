using Demo.Engine;

namespace Demo.Panel;

public static class Panel
{
    public static int Show(Port port, Badge badge) => port.Handle + port.Opened + badge.Id + badge.Id;

    public static void Hand(Reporter reporter) => reporter.Format = value => value.ToString("x");
}
