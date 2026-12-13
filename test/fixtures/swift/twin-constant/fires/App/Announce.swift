// Written again instead of imported.
func announce(_ send: (String, String) -> Void) {
    send("worker:ready", "jobs-default")
}
