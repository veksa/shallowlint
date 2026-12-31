namespace Demo
{
    // Only a test outside Unity calls it, by way of a project that builds this file again.
    public static class Echo
    {
        public static string Twice(string name) => name + name;
    }
}
