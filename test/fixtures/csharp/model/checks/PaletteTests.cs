using Demo.Game;
using NUnit.Framework;

namespace Demo.Checks
{
    public class PaletteTests
    {
        [Test]
        public void StartsEmpty() => Assert.That(new Palette().Colors, Is.Empty);
    }
}
