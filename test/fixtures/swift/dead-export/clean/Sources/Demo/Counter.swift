// Used only from a stored property's initializer and through a labelled call: both are uses.
struct Tally {
    var count = 0
}

func joined(fromApp: [String], paired: [String]) -> [String] { fromApp + paired }

final class Counter {
    private let tally = Tally()

    func names() -> [String] { joined(fromApp: ["a"], paired: ["b"]).padded() }
}

// An extension of a type from outside the repository is not a thing of its own.
extension Array where Element == String {
    func padded() -> [String] { map { " \($0) " } }
}
