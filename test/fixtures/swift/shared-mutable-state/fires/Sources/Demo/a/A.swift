func a() -> Int {
    hooks["x"] = {}
    Registry.active = "a"
    Registry.seen.append("a")
    return counter
}
