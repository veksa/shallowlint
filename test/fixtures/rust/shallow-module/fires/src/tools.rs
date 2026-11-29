pub fn parse(text: &str) -> String { text.trim().to_string() }
pub fn format(value: usize) -> String { value.to_string() }
pub fn load(name: &str) -> usize { name.len() }
pub fn save(name: &str) -> bool { !name.is_empty() }
pub fn open(name: &str) -> String { name.to_uppercase() }
pub fn close(name: &str) -> String { name.to_lowercase() }
pub fn lock(name: &str) -> String { name.chars().rev().collect() }
pub fn unlock(name: &str) -> Option<char> { name.chars().next() }
