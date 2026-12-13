package demo.app

fun respond(write: (String, String) -> Unit) {
    val name = "worker"
    write("application/json", "$name:ready")
}
