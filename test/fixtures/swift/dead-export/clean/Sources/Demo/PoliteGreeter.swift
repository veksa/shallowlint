struct PoliteGreeter: Greeter {
    func greet(_ name: String) -> String { "Good day, \(name)" }
}

func politeGreeter() -> Greeter { PoliteGreeter() }
