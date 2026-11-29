func parse(_ text: String) -> String { text.trimmingCharacters(in: .whitespaces) }
func format(_ value: Int) -> String { String(value) }
func load(_ name: String) -> Int { name.count }
func save(_ name: String) -> Bool { !name.isEmpty }

// Data shapes and enums are what the caller passes in and gets back: knowing them is knowing the data.
struct Request {
    let name: String
}

struct Reply {
    let size: Int
}

struct Options {
    let verbose: Bool
}

enum Level {
    case low, high
}

enum Mode {
    case read, write
}
