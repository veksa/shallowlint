namespace Demo;

public class Line
{
    public double Price { get; init; }
    public int Count { get; init; }
    public double Discount { get; init; }
}

// The original.
public static class Prices
{
    public static double TotalOf(IEnumerable<Line> lines, double tax)
    {
        var total = 0.0;
        foreach (var line in lines)
        {
            var value = line.Price * line.Count;
            total += line.Discount > 0 ? value - value * line.Discount : value;
        }
        if (total > 250)
        {
            total -= 10;
        }
        return Math.Round(total * (1 + tax) * 100) / 100;
    }
}
