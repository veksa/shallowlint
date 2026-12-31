using Vendor.Build;

namespace Demo.Tools
{
    // A package's interface: nothing tells that anybody makes one.
    internal sealed class Stamp : IBuildStep
    {
        public void Apply(string path) { }
    }
}
