public struct Line {
    public let price: Double
    public let count: Int
    public let discount: Double
}

// Copied into App with other names: the same body.
public func totalOf(_ lines: [Line], tax: Double) -> Double {
    var total = 0.0
    for line in lines {
        let cost = line.price * Double(line.count)
        total += line.discount > 0 ? cost - cost * line.discount : cost
    }
    if total > 1000 {
        total -= 50
    }
    return (total * (1 + tax) * 100).rounded() / 100
}
