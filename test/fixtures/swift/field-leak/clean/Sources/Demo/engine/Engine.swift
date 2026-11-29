final class Engine {
    private var speed = 0
    private(set) var runs = 0
    // Written only by a view module's Prop closure: the declaration that wires a view prop.
    var throttle = 0

    func tick() -> Snapshot {
        speed += 1
        runs += 1
        return Snapshot(speed: speed)
    }

    // A nested struct with no methods is a data shape, judged by itself.
    struct Snapshot {
        var speed: Int
    }
}

enum Mode {
    case idle, run
}

// A class the coders read and write field by field declares itself data.
final class Record: Codable {
    var label: String

    init(label: String) {
        self.label = label
    }

    func describe() -> String {
        label
    }
}

// A tank's capacity is a `let`: reading it from other modules is the tank's API, its use stays inside.
final class Tank {
    let capacity: Int
    private var used = 0

    init(capacity: Int) {
        self.capacity = capacity
    }

    func burn() {
        used += 1
    }
}
