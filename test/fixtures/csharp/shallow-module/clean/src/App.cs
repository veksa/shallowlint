namespace Demo;

public static class App
{
    public static Reply Run(Request request, Options options, Level level, Mode mode)
    {
        var name = Tools.Parse(request.Name);
        _ = (options.Verbose, level == Level.High, mode == Mode.Write);
        _ = (Tools.Format(Tools.Load(name)), Tools.Save(name));
        return new Reply(name.Length);
    }
}
