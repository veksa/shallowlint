namespace UnityEngine
{
    using System; using System.Collections; using System.Collections.Generic; using System.Threading;
    public class Object
    {
        public string name { get; set; }
        public HideFlags hideFlags { get; set; }
        public int GetInstanceID() => 0;
        public static implicit operator bool(Object exists) => false;
        public static T Instantiate<T>(T original, params object[] placement) where T : Object => null;
        public static AsyncInstantiateOperation<T> InstantiateAsync<T>(T original, params object[] placement) where T : Object => null;
        public static T FindAnyObjectByType<T>(params object[] filter) where T : Object => null;
        public static T FindFirstObjectByType<T>(params object[] filter) where T : Object => null;
        public static T FindObjectOfType<T>(params object[] filter) where T : Object => null;
        public static T[] FindObjectsByType<T>(params object[] filter) where T : Object => null;
        public static T[] FindObjectsOfType<T>(params object[] filter) where T : Object => null;
        public static void Destroy(Object target, float delay = 0) { }
        public static void DestroyImmediate(Object target, bool assets = false) { }
        public static void DontDestroyOnLoad(Object target) { }
    }
    public class AsyncInstantiateOperation<T> { public T[] Result => null; }
    public class Component : Object
    {
        public Transform transform => null;
        public GameObject gameObject => null;
        public T GetComponent<T>() => default;
        public T GetComponentInChildren<T>(bool inactive = false) => default;
        public T GetComponentInParent<T>(bool inactive = false) => default;
        public T[] GetComponents<T>() => null;
        public T[] GetComponentsInChildren<T>(bool inactive = false) => null;
        public T[] GetComponentsInParent<T>(bool inactive = false) => null;
        public void GetComponents<T>(List<T> into) { }
        public void GetComponentsInChildren<T>(List<T> into) { }
        public void GetComponentsInChildren<T>(bool inactive, List<T> into) { }
        public bool TryGetComponent<T>(out T component) { component = default; return false; }
    }
    public class Transform : Component, IEnumerable
    {
        public Transform parent { get; set; }
        public Transform root => null;
        public int childCount => 0;
        public Transform GetChild(int index) => null;
        public Transform Find(string path) => null;
        public IEnumerator GetEnumerator() => null;
    }
    public class RectTransform : Transform { }
    public sealed class GameObject : Object
    {
        public GameObject(string name = null, params Type[] components) { }
        public Transform transform => null;
        public GameObject gameObject => null;
        public T AddComponent<T>() where T : Component => null;
        public T GetComponent<T>() => default;
        public T GetComponentInChildren<T>(bool inactive = false) => default;
        public T GetComponentInParent<T>(bool inactive = false) => default;
        public T[] GetComponents<T>() => null;
        public T[] GetComponentsInChildren<T>(bool inactive = false) => null;
        public T[] GetComponentsInParent<T>(bool inactive = false) => null;
        public void GetComponents<T>(List<T> into) { }
        public void GetComponentsInChildren<T>(List<T> into) { }
        public void GetComponentsInChildren<T>(bool inactive, List<T> into) { }
        public bool TryGetComponent<T>(out T component) { component = default; return false; }
        public static GameObject Find(string name) => null;
        public static GameObject FindWithTag(string tag) => null;
        public static GameObject CreatePrimitive(PrimitiveType type) => null;
    }
    public class Behaviour : Component { public bool enabled { get; set; } public bool isActiveAndEnabled => false; }
    public class MonoBehaviour : Behaviour
    {
        public Coroutine StartCoroutine(IEnumerator routine) => null;
        public Coroutine StartCoroutine(string method, object value = null) => null;
        public CancellationToken destroyCancellationToken => default;
    }
    public class ScriptableObject : Object
    {
        public static T CreateInstance<T>() where T : ScriptableObject => null;
    }
    public class Coroutine { }
    // Components scripts add, find and derive from; their own members are left out.
    public class Camera : Behaviour { public static Camera main => null; }
    public class Light : Behaviour { }
    public class Animator : Behaviour { }
    public class Animation : Behaviour { }
    public class AudioSource : Behaviour { }
    public class AudioListener : Behaviour { }
    public class Canvas : Behaviour { }
    public class CanvasGroup : Behaviour { }
    public class Collider : Component { }
    public class BoxCollider : Collider { }
    public class SphereCollider : Collider { }
    public class MeshCollider : Collider { }
    public class Rigidbody : Component { }
    public class Renderer : Component { }
    public class MeshRenderer : Renderer { }
    public class SkinnedMeshRenderer : Renderer { }
    public class SpriteRenderer : Renderer { }
    public class LineRenderer : Renderer { }
    public class TrailRenderer : Renderer { }
    public class ParticleSystemRenderer : Renderer { }
    public class MeshFilter : Component { }
    public class ParticleSystem : Component { }
    public interface ISerializationCallbackReceiver { void OnBeforeSerialize(); void OnAfterDeserialize(); }
    public class AndroidJavaProxy { public AndroidJavaProxy(string javaInterface) { } }
    public static class Resources
    {
        public static T Load<T>(string path) where T : Object => null;
        public static T[] LoadAll<T>(string path) where T : Object => null;
        public static T[] FindObjectsOfTypeAll<T>() where T : Object => null;
        public static T GetBuiltinResource<T>(string path) where T : Object => null;
    }
    public static class JsonUtility
    {
        public static T FromJson<T>(string json) => default;
    }
}
namespace UnityEngine.Events
{
    public delegate void UnityAction();
    public delegate void UnityAction<T0>(T0 a);
    public delegate void UnityAction<T0, T1>(T0 a, T1 b);
    public delegate void UnityAction<T0, T1, T2>(T0 a, T1 b, T2 c);
    public class UnityEvent { public void AddListener(UnityAction call) { } public void RemoveListener(UnityAction call) { } public void Invoke() { } public void RemoveAllListeners() { } }
    public class UnityEvent<T0> { public void AddListener(UnityAction<T0> call) { } public void RemoveListener(UnityAction<T0> call) { } public void Invoke(T0 a) { } }
    public class UnityEvent<T0, T1> { public void AddListener(UnityAction<T0, T1> call) { } public void RemoveListener(UnityAction<T0, T1> call) { } public void Invoke(T0 a, T1 b) { } }
}
namespace UnityEditor
{
    public static class AssetDatabase
    {
        public static T LoadAssetAtPath<T>(string path) where T : UnityEngine.Object => null;
    }
    public class Editor : UnityEngine.ScriptableObject { public UnityEngine.Object target { get; set; } public UnityEngine.Object[] targets => null; }
    public class EditorWindow : UnityEngine.ScriptableObject
    {
        public static T GetWindow<T>(params object[] options) where T : EditorWindow => null;
        public static T CreateWindow<T>(params object[] options) where T : EditorWindow => null;
    }
}

namespace UnityEngine.EventSystems
{
    public class BaseEventData { }
    public class PointerEventData : BaseEventData { }
    public class AxisEventData : BaseEventData { }
    public class UIBehaviour : MonoBehaviour { }
    public interface IEventSystemHandler { }
    public interface IPointerDownHandler : IEventSystemHandler { void OnPointerDown(PointerEventData eventData); }
    public interface IPointerUpHandler : IEventSystemHandler { void OnPointerUp(PointerEventData eventData); }
    public interface IPointerClickHandler : IEventSystemHandler { void OnPointerClick(PointerEventData eventData); }
    public interface IPointerEnterHandler : IEventSystemHandler { void OnPointerEnter(PointerEventData eventData); }
    public interface IPointerExitHandler : IEventSystemHandler { void OnPointerExit(PointerEventData eventData); }
    public interface IPointerMoveHandler : IEventSystemHandler { void OnPointerMove(PointerEventData eventData); }
    public interface IInitializePotentialDragHandler : IEventSystemHandler { void OnInitializePotentialDrag(PointerEventData eventData); }
    public interface IBeginDragHandler : IEventSystemHandler { void OnBeginDrag(PointerEventData eventData); }
    public interface IDragHandler : IEventSystemHandler { void OnDrag(PointerEventData eventData); }
    public interface IEndDragHandler : IEventSystemHandler { void OnEndDrag(PointerEventData eventData); }
    public interface IDropHandler : IEventSystemHandler { void OnDrop(PointerEventData eventData); }
    public interface IScrollHandler : IEventSystemHandler { void OnScroll(PointerEventData eventData); }
    public interface ISelectHandler : IEventSystemHandler { void OnSelect(BaseEventData eventData); }
    public interface IDeselectHandler : IEventSystemHandler { void OnDeselect(BaseEventData eventData); }
    public interface ISubmitHandler : IEventSystemHandler { void OnSubmit(BaseEventData eventData); }
    public interface ICancelHandler : IEventSystemHandler { void OnCancel(BaseEventData eventData); }
    public interface IMoveHandler : IEventSystemHandler { void OnMove(AxisEventData eventData); }
    public interface IUpdateSelectedHandler : IEventSystemHandler { void OnUpdateSelected(BaseEventData eventData); }
}
namespace UnityEngine.UI
{
    public class Graphic : UnityEngine.EventSystems.UIBehaviour { }
    public class MaskableGraphic : Graphic { }
    public class Image : MaskableGraphic { }
    public class RawImage : MaskableGraphic { }
    public class Text : MaskableGraphic { }
    public class Selectable : UnityEngine.EventSystems.UIBehaviour { }
    public class Button : Selectable { public UnityEngine.Events.UnityEvent onClick => null; }
    public class Toggle : Selectable { }
    public class Slider : Selectable { }
    public class ScrollRect : UnityEngine.EventSystems.UIBehaviour { }
    public class Mask : UnityEngine.EventSystems.UIBehaviour { }
    public class RectMask2D : UnityEngine.EventSystems.UIBehaviour { }
    public class LayoutGroup : UnityEngine.EventSystems.UIBehaviour { }
    public class CanvasScaler : UnityEngine.EventSystems.UIBehaviour { }
    public class GraphicRaycaster : UnityEngine.EventSystems.UIBehaviour { }
}
namespace TMPro
{
    public class TMP_Text : UnityEngine.UI.MaskableGraphic { public string text { get; set; } }
    public class TextMeshProUGUI : TMP_Text { }
    public class TextMeshPro : TMP_Text { }
    public class TMP_InputField : UnityEngine.UI.Selectable { public string text { get; set; } }
}
