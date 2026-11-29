import Foundation

// State its own file keeps: others reach it only through functions.
private var counter = 0
private var seen: [String] = []

func bump() {
    counter += 1
    seen.append(String(counter))
}

func count() -> Int { counter }

// Values nothing changes once they are built.
let limit = 3
var started = Date()

enum Registry {
    static let id = 1
    static let names = ["a", "b"]
}
