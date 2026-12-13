package demo.events

const val READY_EVENT = "worker:ready"

fun announce(send: (String) -> Unit) {
    send("worker:ready")
}
