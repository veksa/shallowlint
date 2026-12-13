use std::env;

pub fn stage() -> String {
    env::var("APP_STAGE").unwrap_or_else(|_| "dev".into())
}
