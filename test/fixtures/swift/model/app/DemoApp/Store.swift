import Observation

@Observable
final class Store {
    var count = 0
    private(set) var history: [Int] = []

    var isEmpty: Bool { count == 0 }

    func reset() {
        history.append(count)
        count = 0
    }
}

extension Store {
    static let limit = 10
}

extension Int {
    var doubled: Int { self * 2 }
}
