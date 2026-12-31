using Vendor.Mail;

namespace Demo;

public static class Program
{
    public static void Main()
    {
        Postman.Deliver(new Phone());
        IDoor door = new Gate();
        door.Opened += () => Console.WriteLine(door.Width);
    }
}
