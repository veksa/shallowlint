import Foundation

struct Child {
    let pid: Int32
    let output: [String]
}

final class Manager {
    private var current: Child?
    private let pidFile = "/var/run/indexer.pid"

    /// Ends the processes a crashed run left behind.
    func killOrphans(_ running: [Int32: String]) -> Int {
        var killed = 0
        for (pid, command) in running {
            if command.contains("indexer") && pid != current?.pid {
                signal(pid, "KILL")
                killed += 1
            }
        }
        if FileManager.default.fileExists(atPath: pidFile) {
            try? FileManager.default.removeItem(atPath: pidFile)
        }
        return killed
    }

    func startService(_ args: [String]) throws -> Child {
        _ = killOrphans([:])
        guard let started = spawn("indexer", ["--port", "7001"] + args) else {
            throw NSError(domain: "indexer did not start", code: 1)
        }
        try String(started.pid).write(toFile: pidFile, atomically: true, encoding: .utf8)
        current = started
        return started
    }

    func waitReady(_ attempts: Int) -> Bool {
        for attempt in 0..<attempts {
            if status("http://127.0.0.1:7001/health") == 200 {
                return true
            }
            Thread.sleep(forTimeInterval: Double(250 * (attempt + 1)) / 1000)
        }
        print("indexer did not get ready")
        return false
    }

    func stopService() {
        guard let child = current else {
            return
        }
        signal(child.pid, "KILL")
        try? FileManager.default.removeItem(atPath: pidFile)
        print("indexer stopped", child.pid)
        current = nil
    }

    func tailLog(_ lines: Int) -> [String] {
        guard let child = current else {
            return []
        }
        let output = child.output.filter { !$0.trimmingCharacters(in: .whitespaces).isEmpty }
        return Array(output.suffix(lines))
    }

    func installService(_ home: String, _ version: String) throws -> String {
        let folder = home + "/services/indexer/" + version
        let marker = folder + "/installed"
        if let installed = try? String(contentsOfFile: marker, encoding: .utf8), installed == version {
            return folder
        }
        guard spawn("tar", ["-xzf", home + "/downloads/indexer-" + version + ".tgz", "-C", folder]) != nil else {
            throw NSError(domain: "indexer did not unpack", code: 2)
        }
        try version.write(toFile: marker, atomically: true, encoding: .utf8)
        return folder
    }

    private func spawn(_ command: String, _ args: [String]) -> Child? { nil }
    private func signal(_ pid: Int32, _ name: String) {}
    private func status(_ url: String) -> Int { 200 }
}
