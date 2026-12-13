import Foundation

/// Keeps one file per entry.
struct DiskShelf {
    let folder: String

    func readEntry(_ key: String) -> String? {
        let path = folder + "/" + key + ".txt"
        guard let data = FileManager.default.contents(atPath: path), !data.isEmpty else {
            return nil
        }
        return String(decoding: data, as: UTF8.self)
    }

    func writeEntry(_ key: String, _ value: String) throws {
        try FileManager.default.createDirectory(atPath: folder, withIntermediateDirectories: true)
        try value.write(toFile: folder + "/" + key + ".txt", atomically: true, encoding: .utf8)
    }

    func listEntries(_ prefix: String) -> [String] {
        let names = (try? FileManager.default.contentsOfDirectory(atPath: folder)) ?? []
        return names.filter { $0.hasSuffix(".txt") }.map { String($0.dropLast(4)) }.filter { $0.hasPrefix(prefix) }.sorted()
    }

    func dropEntry(_ key: String) -> Bool {
        guard readEntry(key) != nil else {
            return false
        }
        return (try? FileManager.default.removeItem(atPath: folder + "/" + key + ".txt")) != nil
    }
}
