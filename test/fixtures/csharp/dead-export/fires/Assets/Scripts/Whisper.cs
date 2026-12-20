namespace Demo
{
    // Only the test calls it: a test does not keep code alive.
    public static class Whisper
    {
        public static string Quiet(string name) => name.ToLowerInvariant();
    }
}
