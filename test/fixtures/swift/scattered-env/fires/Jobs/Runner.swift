import Foundation

func currentStage() -> String {
    ProcessInfo.processInfo.environment["APP_STAGE"] ?? "dev"
}
