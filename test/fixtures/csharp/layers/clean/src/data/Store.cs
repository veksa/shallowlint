namespace Demo.Data;

// data -> domain is allowed in the config.
public static class Store
{
    public static List<Domain.Item> Load() => new();
}
