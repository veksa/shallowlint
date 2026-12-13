pub fn cache() -> String {
    std::env::var("HOME").unwrap_or_default() + "/.cache"
}
