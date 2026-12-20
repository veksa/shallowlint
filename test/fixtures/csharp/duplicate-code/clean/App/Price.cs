namespace Demo;

public class Line
{
    public double Cost { get; init; }
    public int Amount { get; init; }
    public double Rebate { get; init; }
}

// The shape of TotalOf, other fields: not a copy.
public static class Prices
{
    public static double CartTotal(IEnumerable<Line> rows, double rate)
    {
        var sum = 0.0;
        foreach (var row in rows)
        {
            var value = row.Cost * row.Amount;
            sum += row.Rebate > 0 ? value - value * row.Rebate : value;
        }
        if (sum > 250)
        {
            sum -= 10;
        }
        return Math.Round(sum * (1 + rate) * 100) / 100;
    }
}
