namespace Demo
{
    // Nothing names it, but it implements a live interface: something finds it by that interface.
    public class LoudGreeter : IGreeter
    {
        public string Greet(string name) => $"HELLO, {name}";
    }
}
