package demo.jobs

fun cache(): String = (System.getenv("HOME") ?: "/tmp") + "/.cache"
