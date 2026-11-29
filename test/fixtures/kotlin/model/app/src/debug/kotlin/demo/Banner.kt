package demo

// The debug build's variant of `banner`; the release one returns nothing.
internal fun banner(name: String): String? = "debug $name"
