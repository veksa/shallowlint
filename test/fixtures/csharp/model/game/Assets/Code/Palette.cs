using UnityEngine;

namespace Demo.Game
{
    [CreateAssetMenu]
    public class Palette : ScriptableObject
    {
        public Color[] Colors = new Color[0];
    }

    public struct Color
    {
        public float R, G, B;
    }
}
