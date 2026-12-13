import Foundation

func cache() -> String {
    (ProcessInfo.processInfo.environment["HOME"] ?? "/tmp") + "/.cache"
}
