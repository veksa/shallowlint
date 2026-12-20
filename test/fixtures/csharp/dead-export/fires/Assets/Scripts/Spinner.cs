using UnityEngine;

namespace Demo
{
    // Nothing in the code names it: the scene attaches it, and Unity calls its messages and the button's handler.
    public class Spinner : MonoBehaviour
    {
        [SerializeField] float speed = 1;

        void Update()
        {
#if UNITY_EDITOR
            transform.name = EditorSpeeds.Of(speed).ToString();
#else
            transform.name = Speeds.Of(speed).ToString();
#endif
        }

        public void OnPressed() => speed *= 2;
    }
}
