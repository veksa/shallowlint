public struct Line {
    public let cost: Double
    public let amount: Int
    public let rebate: Double
}

// The shape of totalOf, other fields: not a copy.
public func cartTotal(_ rows: [Line], rate: Double) -> Double {
    var sum = 0.0
    for row in rows {
        let value = row.cost * Double(row.amount)
        sum += row.rebate > 0 ? value - value * row.rebate : value
    }
    if sum > 250 {
        sum -= 10
    }
    return (sum * (1 + rate) * 100).rounded() / 100
}
