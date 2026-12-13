pub fn stage() -> String {
    std::env::var("APP_STAGE").unwrap_or("local".to_string())
}
