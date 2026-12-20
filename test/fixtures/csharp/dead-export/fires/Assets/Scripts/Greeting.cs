namespace Demo
{
    public interface IGreeter
    {
        string Greet(string name);
    }

    public static class Greeting
    {
        public static IGreeter Polite() => new PoliteGreeter();

        sealed class PoliteGreeter : IGreeter
        {
            public string Greet(string name) => $"Good day, {name}";
        }
    }
}
