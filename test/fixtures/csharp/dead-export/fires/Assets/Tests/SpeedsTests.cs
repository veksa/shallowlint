using NUnit.Framework;

namespace Demo.Tests
{
    public class SpeedsTests
    {
        [Test]
        public void Turns() => Assert.That(Speeds.Of(1), Is.EqualTo(360));
    }
}
