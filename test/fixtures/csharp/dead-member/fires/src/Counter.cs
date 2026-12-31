using Demo.Ports;
using Vendor.Mail;

namespace Demo;

/// <summary>Meets an interface of another assembly, one member of it in the base.</summary>
public sealed class Counter : Desk, ICounter
{
    Action<Stamp>? sold;
    Stamp last = new();

    /// <summary>The interface has a `Send` of two parameters, but not of these: one is no stamp.</summary>
    public void Send(string letter, string address) => Console.WriteLine(letter + address);

    public event Action<Stamp>? Sold
    {
        add => sold += value;
        remove => sold -= value;
    }

    public Stamp Last => last;

    public void Send(string letter, Stamp stamp)
    {
        last = stamp;
        sold?.Invoke(stamp);
    }

    public void Wrap<TThing>(TThing thing, Stamp stamp) => last = stamp;

    /// <summary>Nor does it have a `Send` of three.</summary>
    public void Send(string letter, Stamp stamp, int copies) => Console.WriteLine(letter + copies);
}

public abstract class Desk
{
    public void Sort(Stamp stamp) => Console.WriteLine(stamp);
}
