public final class Formatter {
    public static let shared = Formatter()
    public var prefix = "#"
    fileprivate var calls = 0

    public init() {}

    public func label(for value: Int) -> String {
        calls += 1
        return prefix + String(value)
    }
}

public enum Unit: String, Codable {
    case none
    case percent = "%"
}

public struct Reading: Codable {
    public var value: Int
    public var unit: Unit
}

public protocol Source {
    var name: String { get }
    func read() -> Reading
}

public typealias Readings = [Reading]
