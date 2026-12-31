using UnityEditor.Android;

namespace Demo.Tools
{
    // Unity makes one for every Android build and calls it: no code names it.
    internal sealed class Signing : IPostGenerateGradleAndroidProject
    {
        public int callbackOrder => 0;

        public void OnPostGenerateGradleAndroidProject(string path) { }
    }

    // The same step in newer editors.
    internal sealed class Manifest : AndroidProjectFilesModifier
    {
        public override void OnModifyAndroidProjectFiles(AndroidProjectFiles files) { }
    }
}
