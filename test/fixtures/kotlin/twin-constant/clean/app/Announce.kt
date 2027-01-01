package demo.app

fun respond(write: (String, String) -> Unit) {
    val name = "worker"
    write("application/json", "$name:ready")
}

const val CHANNEL_ID = "daily_digest"

fun notify(post: (String) -> Unit) {
    post(CHANNEL_ID)
}
