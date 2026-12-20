namespace Demo.Domain;

public static class Totals
{
    public static int Total() => Data.Store.Load().Count + Ui.Theme.Accent.Length;
}
