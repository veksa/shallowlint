namespace Demo.Data;

public record Item(string Id);

public static class Store
{
    public static List<Item> Load() => new();
}
