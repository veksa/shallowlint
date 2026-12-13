enum Events {
    static let ready = "worker:ready"

    static func announce(_ send: (String) -> Void) {
        send("worker:ready")
    }
}
