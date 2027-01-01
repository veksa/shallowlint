package demo.push

// The type of a message the server sends. That a channel of notifications is called alike is no reason to rename both.
const val MESSAGE_TYPE = "daily_digest"

fun isDigest(type: String): Boolean = type == MESSAGE_TYPE
