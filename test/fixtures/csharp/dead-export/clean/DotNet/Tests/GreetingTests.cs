using NUnit.Framework;

namespace Demo.Tests
{
    public class GreetingTests
    {
        [Test]
        public void Greets() => Assert.That(Greeting.Polite().Greet("Ann"), Is.EqualTo("Good day, Ann"));
    }
}
