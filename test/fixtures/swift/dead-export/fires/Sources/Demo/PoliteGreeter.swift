struct PoliteGreeter: Greeter {
    func greet(_ name: String) -> String { "Good day, \(name)" }
}

func politeGreeter() -> Greeter { PoliteGreeter() }

// An overload nobody calls: the call above names no label, so it goes to the other one.
func politeGreeter(formal: Bool) -> Greeter { PoliteGreeter() }
