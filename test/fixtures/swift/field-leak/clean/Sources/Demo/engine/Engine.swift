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
