namespace Demo.Engine;

public class Engine
{
    public int Speed;
    internal int Load;
    int ticks;

    public void Tick()
    {
        ticks++;
        Speed++;
    }
}

/// <summary>A gauge with behaviour: its level is its state, kept by its own methods.</summary>
public class Gauge
{
    public int Level { get; set; }
    int bumps;

    public void Bump()
    {
        Level++;
        bumps++;
    }
}

/// <summary>A list the account keeps: others add to it behind its back.</summary>
public class Account
{
    public readonly List<int> Payments = new();
    public int Balance { get; private set; }

    public void Deposit(int amount)
    {
        Payments.Add(amount);
        Balance += amount;
    }
}
