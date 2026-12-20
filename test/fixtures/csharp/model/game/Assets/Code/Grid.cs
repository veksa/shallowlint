using Demo.Rules;
using UnityEngine;

namespace Demo.Game
{
    /// <summary>Its parts are one module: the main part is the file named after it.</summary>
    public partial class Grid : MonoBehaviour
    {
        [SerializeField] Palette palette;

        public int Steps { get; private set; }

        void Awake()
        {
            Steps = 0;
#if UNITY_IOS
            // Read in a build for iOS only: the code here is not dead.
            Haptics.Tap();
#endif
        }

        public string Name(Cell cell) => cell.Name() + palette.name;
    }
}
