using UnityEditor;

namespace Demo.Tools
{
    // The editor's menu runs it.
    static class Exporter
    {
        [MenuItem("Tools/Export")]
        static void Export() => Packing.Pack();
    }
}
