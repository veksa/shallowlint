using Demo.Rules;
using NUnit.Framework;

namespace Demo.Rules.Tests
{
    public class TableTests
    {
        [Test]
        public void Keeps()
        {
            var table = new Table();
            table.Put(new Cell(1, 2), 3);
            Assert.That(table[new Cell(1, 2)], Is.EqualTo(3));
        }
    }
}
