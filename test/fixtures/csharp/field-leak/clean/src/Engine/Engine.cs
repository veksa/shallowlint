namespace Demo.Engine;

public class Engine
{
    int speed;
    int ticks;

    public void SetSpeed(int value) => speed = value;

    public void Tick()
    {
        ticks++;
        speed++;
    }
}

/// <summary>A value: compared and copied by its fields, which are what it is.</summary>
public struct Point
{
    public int X;
    public int Y;
}

/// <summary>A record: built, copied with `with`, never changed in place.</summary>
public record Badge(int Id, string Name);

/// <summary>Filled in by whoever builds it.</summary>
public class Settings
{
    public bool Verbose { get; set; }
    public int Level { get; set; }

    public string Describe() => Verbose ? "verbose" : "quiet";
}

/// <summary>Set once, in its constructor, and read through the class's API.</summary>
public class Port
{
    public readonly int Handle;
    public int Opened { get; }

    public Port(int handle) => (Handle, Opened) = (handle, 1);

    public bool IsOpen() => Opened > 0;
}

/// <summary>An input others hand in, as a method would take it.</summary>
public class Reporter
{
    public Func<int, string> Format { private get; set; } = value => value.ToString();

    public string Report(int value) => Format(value);
}
