public struct Line {
    public let price: Double
    public let count: Int
    public let discount: Double
}

// The copy.
public func cartTotal(_ rows: [Line], rate: Double) -> Double {
    var sum = 0.0
    for row in rows {
        let value = row.price * Double(row.count)
        sum += row.discount > 0 ? value - value * row.discount : value
    }
    if sum > 250 {
        sum -= 10
    }
    return (sum * (1 + rate) * 100).rounded() / 100
}
