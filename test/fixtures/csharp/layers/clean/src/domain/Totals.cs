namespace Demo.Domain;

public record Item(string Id);

public static class Totals
{
    public static int Total() => Data.Store.Load().Count;
}
