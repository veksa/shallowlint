func respond(_ write: (String, String) -> Void) {
    let name = "worker"
    write("application/json", "\(name):ready")
}
