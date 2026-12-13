package demo.app

// Written again instead of imported.
fun announce(send: (String, String) -> Unit) {
    send("worker:ready", "jobs-default")
}
