protocol Greeter {
    func greet(_ name: String) -> String
}

// Only the test calls it: a test does not keep code alive.
func whisper(_ name: String) -> String { name.lowercased() }
