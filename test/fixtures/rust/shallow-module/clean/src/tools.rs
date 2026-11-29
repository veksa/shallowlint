pub fn parse(text: &str) -> String { text.trim().to_string() }
pub fn format(value: usize) -> String { value.to_string() }
pub fn load(name: &str) -> usize { name.len() }
pub fn save(name: &str) -> bool { !name.is_empty() }

// Data shapes and enums are what the caller passes in and gets back: knowing them is knowing the data.
pub struct Request {
    pub name: String,
}

pub struct Reply {
    pub size: usize,
}

pub struct Options {
    pub verbose: bool,
}

pub enum Level {
    Low,
    High,
}

pub enum Mode {
    Read,
    Write,
}
