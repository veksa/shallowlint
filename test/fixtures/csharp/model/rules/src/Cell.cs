namespace Demo.Rules
{
    public readonly record struct Cell(int Column, int Row);

    public static class CellText
    {
        public static string Name(this Cell cell) => $"{(char)('a' + cell.Column)}{cell.Row + 1}";
    }

    /// <summary>Internal: the tests see it through InternalsVisibleTo.</summary>
    internal sealed class Table
    {
        readonly int[] cells = new int[16];

        internal int this[Cell cell] => cells[cell.Row * 4 + cell.Column];

        internal void Put(Cell cell, int value) => cells[cell.Row * 4 + cell.Column] = value;
    }
}
