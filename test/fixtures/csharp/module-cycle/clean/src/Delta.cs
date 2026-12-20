namespace Demo;

public sealed class Delta
{
    readonly Timing timing;

    // An enum handed to the constructor is a value, not a service it needs built: no edge back to Gamma.
    public Delta(Timing timing) => this.timing = timing;

    public int Order => (int)timing;
}
