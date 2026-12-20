namespace Demo.Core;

public static class Config
{
    public static string Stage() => Environment.GetEnvironmentVariable("APP_STAGE") ?? "local";
}
