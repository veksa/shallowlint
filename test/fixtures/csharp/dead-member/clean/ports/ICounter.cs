using Vendor.Mail;

namespace Demo.Ports;

/// <summary>`Stamp` is a type of the package: nothing in the repository tells what it is.</summary>
public interface ICounter
{
    event Action<Stamp>? Sold;
    Stamp Last { get; }
    void Send(string letter, Stamp stamp);
    void Sort(Stamp stamp);
    void Wrap<T>(T thing, Stamp stamp);
}
