using UnityEditor;

namespace Demo.Game.Tools
{
    [CustomEditor(typeof(Grid))]
    class GridEditor : Editor
    {
        public override void OnInspectorGUI() => ((Grid)target).Play();
    }
}
