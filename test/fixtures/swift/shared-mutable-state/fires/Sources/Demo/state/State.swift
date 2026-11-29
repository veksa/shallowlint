// Globals the rest of the code changes and reads behind each other's backs.
var counter = 0
var hooks: [String: () -> Void] = [:]
let limit = 3

func bump() {
    counter += 1
}

enum Registry {
    static var active: String?
    static var seen: [String] = []
    static let id = 1
}
