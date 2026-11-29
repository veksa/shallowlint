import Observation

final class Engine {
    var speed = 0
    internal var load = 0
    private var ticks = 0
    var onStop: (() -> Void)?
    // A `let` never changes: reading it is the engine's API, wherever it is read.
    let id: Int

    init(id: Int) {
        self.id = id
    }

    func tick() {
        ticks += 1
        speed += 1
        if speed > 9 { onStop?() }
    }

    // A nested class is an owner of its own: its state leaks even though Engine's other fields stay inside.
    final class Gauge {
        var level: Int

        init(level: Int) {
            self.level = level
        }

        func bump() {
            level += 1
        }
    }
}

// Observed state is there for views to read, not for others to write.
@Observable
final class Throttle {
    var position = 0

    func reset() {
        position = 0
    }
}
