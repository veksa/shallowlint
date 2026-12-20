namespace Demo;

public static class App
{
    public static string Run()
    {
        var name = Tools.Parse(" a ");
        return $"{Tools.Format(Tools.Load(name))} {Tools.Save(name)} {Tools.Open(name)} {Tools.Close(name)} {Tools.Lock(name)} {Tools.Unlock(name)}";
    }
}
