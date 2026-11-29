import Combine
import Observation

// The state of an @Observable class and @Published properties are made for views to read.
@Observable
final class Counter {
    var count = 0

    func increment() {
        count += 1
    }
}

final class Session: ObservableObject {
    @Published var user = ""

    func signIn(_ name: String) {
        user = name
    }
}

func fill(tank: Tank) -> Int {
    tank.capacity
}
