import Kit

// The top-level code of main.swift runs at once: its uses are eager.
let formatter = Formatter.shared
formatter.prefix = ">"
print(formatter.label(for: 1))
