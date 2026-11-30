struct PoliteGreeter: Greeter {
    func greet(_ name: String) -> String { "Good day, \(name)" }
}

func politeGreeter() -> Greeter { PoliteGreeter() }

// Each overload is called by its labels; one passed by name keeps every overload it may be.
func politeGreeter(formal: Bool) -> Greeter { PoliteGreeter() }

func greeting(_ name: String) -> String { "hi \(name)" }

func greeting(_ name: String, loud: Bool) -> String { loud ? "HI \(name)" : "hi \(name)" }

// A trailing closure fills a labelled parameter too: the call below may be either overload.
func later(_ delay: Int, _ start: () -> Void) { start() }

func later(_ delay: Int, run work: () -> Void) { work() }
