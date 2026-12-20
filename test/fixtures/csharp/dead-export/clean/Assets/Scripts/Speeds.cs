namespace Demo
{
    public static class Speeds
    {
        public static float Of(float speed) => speed * 360;
    }

    /// <summary>Used only in the editor's build, which Unity defines `UNITY_EDITOR` for: alive all the same.</summary>
    public static class EditorSpeeds
    {
        public static float Of(float speed) => speed * 720;
    }
}
