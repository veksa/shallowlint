// Nothing names it, but it conforms to a live protocol: something finds it by that protocol.
struct LoudGreeter: Greeter {
    func greet(_ name: String) -> String { "HELLO, \(name)" }
}
