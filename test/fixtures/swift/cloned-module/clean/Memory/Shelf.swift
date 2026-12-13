/// Keeps entries in a dictionary, up to a limit.
final class MemoryShelf {
    private var entries: [String: String] = [:]
    private var order: [String] = []
    private let limit: Int

    init(limit: Int) {
        self.limit = limit
    }

    func readEntry(_ key: String) -> String? {
        guard let value = entries[key] else {
            return nil
        }
        order.removeAll { $0 == key }
        order.append(key)
        return value
    }

    func writeEntry(_ key: String, _ value: String) throws {
        entries[key] = value
        order.removeAll { $0 == key }
        order.append(key)
        while order.count > limit {
            entries.removeValue(forKey: order.removeFirst())
        }
    }

    func listEntries(_ prefix: String) -> [String] {
        var keys: [String] = []
        for key in order where key.hasPrefix(prefix) {
            keys.append(key)
        }
        return keys
    }

    func dropEntry(_ key: String) -> Bool {
        let dropped = entries.removeValue(forKey: key) != nil
        order.removeAll { $0 == key }
        if dropped && entries.isEmpty {
            print("memory shelf: empty after dropping", key)
        }
        return dropped
    }
}
