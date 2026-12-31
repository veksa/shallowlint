namespace Demo.Tools
{
    // No code calls these methods: a build starts each by its full name.
    public static class Shipping
    {
        // release.config.mjs names it.
        public static void Android() { }

        // A comment of stand.py names it.
        public static void Stand() { }

        // desktop.sh passes the one of these two it runs in a variable.
        public static void Desktop() { }
        public static void RemakeDesktop() { }

        // Run by hand: unity -batchmode -quit -projectPath . -executeMethod Demo.Tools.Shipping.Preview
        public static void Preview() { }

        // Nothing but this comment names Demo.Tools.Shipping.Nobody.
        public static void Nobody() { }
    }
}
