using Vendor.Mail;

namespace Demo;

/// <summary>Meets an interface of a package: the package calls these members, through the interface alone.</summary>
public sealed class Phone : IMailbox
{
    readonly List<string> letters = [];
    Action<string>? arrived;

    event Action<string>? IMailbox.Arrived
    {
        add => arrived += value;
        remove => arrived -= value;
    }

    int IMailbox.Count => letters.Count;

    bool IMailbox.IsOpen { get; set; }

    string IMailbox.this[int index] => letters[index];

    void IMailbox.Put(string letter)
    {
        letters.Add(letter);
        arrived?.Invoke(letter);
    }

    /// <summary>These three are private and of no interface.</summary>
    event Action<string>? Dropped
    {
        add => arrived += value;
        remove => arrived -= value;
    }

    int Weight => letters.Count * 20;

    void Shake() => letters.Clear();
}
