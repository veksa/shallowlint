func parse(_ text: String) -> String { text.trimmingCharacters(in: .whitespaces) }
func format(_ value: Int) -> String { String(value) }
func load(_ name: String) -> Int { name.count }
func save(_ name: String) -> Bool { !name.isEmpty }
func open(_ name: String) -> String { name.uppercased() }
func close(_ name: String) -> String { name.lowercased() }
func lock(_ name: String) -> String { String(name.reversed()) }
func unlock(_ name: String) -> Character? { name.first }
