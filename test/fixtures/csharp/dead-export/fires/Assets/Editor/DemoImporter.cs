using UnityEditor.AssetImporters;

namespace Demo.Tools
{
    [ScriptedImporter(1, "demo")]
    public sealed class DemoImporter : ScriptedImporter
    {
        public override void OnImportAsset(AssetImportContext context) { }

        // The editor asks for it by this name, before it imports the file.
        static string[] GatherDependenciesFromSourceFile(string path) => new[] { path + ".txt" };

        // Nobody asks for this one.
        static string[] GatherNames(string path) => new[] { path };
    }
}
