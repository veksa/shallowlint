namespace Demo;

public interface IDoor
{
    event Action? Opened;
    int Width { get; }
}

/// <summary>Meets an interface of the repository.</summary>
public sealed class Gate : IDoor
{
    Action? opened;

    event Action? IDoor.Opened
    {
        add => opened += value;
        remove => opened -= value;
    }

    int IDoor.Width => 3;
}
