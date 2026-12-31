using NUnit.Framework;

namespace Demo.Tests
{
    public class EchoTests
    {
        [Test]
        public void Repeats() => Assert.That(Echo.Twice("hi"), Is.EqualTo("hihi"));
    }
}
