package demo.jobs

fun stage(): String = System.getenv("APP_STAGE") ?: "dev"
