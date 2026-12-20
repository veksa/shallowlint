using NUnit.Framework;

namespace Demo.Tests
{
    public class WhisperTests
    {
        [Test]
        public void Whispers() => Assert.That(Whisper.Quiet("HI"), Is.EqualTo("hi"));
    }
}
