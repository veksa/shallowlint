namespace Demo.Jobs;

public static class Run
{
    public static string Stage() => Environment.GetEnvironmentVariable("APP_STAGE") ?? "dev";
}
