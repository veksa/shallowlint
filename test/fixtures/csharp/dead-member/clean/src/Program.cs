using Demo.Ports;
using Vendor.Mail;

namespace Demo;

public static class Program
{
    public static void Main()
    {
        Postman.Deliver(new Phone());
        IDoor door = new Gate();
        door.Opened += () => Console.WriteLine(door.Width);
        ICounter counter = new Counter();
        counter.Sold += stamp => Console.WriteLine(stamp);
        counter.Send("Dear", counter.Last);
        counter.Sort(counter.Last);
        counter.Wrap("Book", counter.Last);
        Console.WriteLine(Warmup.Done);
    }
}
