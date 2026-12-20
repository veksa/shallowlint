using UnityEngine;

namespace Demo
{
    // Unity calls it when the game starts.
    static class Boot
    {
        [RuntimeInitializeOnLoadMethod]
        static void Start() => Debug.Log(Greeting.Polite().Greet("world"));
    }
}
