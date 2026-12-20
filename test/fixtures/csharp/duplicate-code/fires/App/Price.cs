namespace Demo;

public class Line
{
    public double Price { get; init; }
    public int Count { get; init; }
    public double Discount { get; init; }
}

// The copy.
public static class Prices
{
    public static double CartTotal(IEnumerable<Line> rows, double rate)
    {
        var sum = 0.0;
        foreach (var row in rows)
        {
            var value = row.Price * row.Count;
            sum += row.Discount > 0 ? value - value * row.Discount : value;
        }
        if (sum > 250)
        {
            sum -= 10;
        }
        return Math.Round(sum * (1 + rate) * 100) / 100;
    }
}
