import Foundation

struct Child {
    let pid: Int32
    let output: [String]
}

final class Manager {
    private var current: Child?
    private let pidFile = "/var/run/mailer.pid"

    /// Ends the processes a crashed run left behind.
    func killOrphans(_ running: [Int32: String]) -> Int {
        var killed = 0
        for (pid, command) in running {
            if command.contains("mailer") && pid != current?.pid {
                signal(pid, "KILL")
                killed += 1
                print("mailer: killed an orphan", pid)
            }
        }
        if FileManager.default.fileExists(atPath: pidFile) {
            try? FileManager.default.removeItem(atPath: pidFile)
        }
        return killed
    }

    func startService(_ args: [String]) throws -> Child {
        _ = killOrphans([:])
        guard let started = spawn("mailer", ["--port", "7002"] + args) else {
            throw NSError(domain: "mailer did not start", code: 1)
        }
        try String(started.pid).write(toFile: pidFile, atomically: true, encoding: .utf8)
        current = started
        print("mailer started", started.pid)
        return started
    }

    func waitReady(_ attempts: Int) -> Bool {
        for attempt in 0..<attempts {
            if status("http://127.0.0.1:7002/health") == 200 {
                return true
            }
            if attempt > 10 {
                break
            }
            Thread.sleep(forTimeInterval: Double(500 * (attempt + 1)) / 1000)
        }
        print("mailer did not get ready")
        return false
    }

    func stopService() {
        guard let child = current else {
            return
        }
        // Lets the service finish its work before it is killed.
        signal(child.pid, "TERM")
        Thread.sleep(forTimeInterval: 1)
        signal(child.pid, "KILL")
        try? FileManager.default.removeItem(atPath: pidFile)
        print("mailer stopped", child.pid)
        current = nil
    }

    func tailLog(_ lines: Int) -> [String] {
        guard let child = current else {
            return []
        }
        print("mailer: tail of", lines)
        let output = child.output.filter { !$0.trimmingCharacters(in: .whitespaces).isEmpty }
        return Array(output.suffix(lines))
    }

    func installService(_ home: String, _ version: String) throws -> String {
        let folder = home + "/services/mailer/" + version
        let marker = folder + "/installed"
        if let installed = try? String(contentsOfFile: marker, encoding: .utf8), installed == version {
            return folder
        }
        guard spawn("tar", ["-xzf", home + "/downloads/mailer-" + version + ".tgz", "-C", folder]) != nil else {
            throw NSError(domain: "mailer did not unpack", code: 2)
        }
        try version.write(toFile: marker, atomically: true, encoding: .utf8)
        print("mailer installed", version)
        return folder
    }

    private func spawn(_ command: String, _ args: [String]) -> Child? { nil }
    private func signal(_ pid: Int32, _ name: String) {}
    private func status(_ url: String) -> Int { 200 }
}
