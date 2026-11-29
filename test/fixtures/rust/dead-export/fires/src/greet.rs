pub trait Greeter {
    fn greet(&self, name: &str) -> String;
}

struct PoliteGreeter;

impl Greeter for PoliteGreeter {
    fn greet(&self, name: &str) -> String {
        format!("Good day, {name}")
    }
}

pub fn polite_greeter() -> Box<dyn Greeter> {
    Box::new(PoliteGreeter)
}

// Only the test calls it: a test does not keep code alive.
pub fn whisper(name: &str) -> String {
    name.to_lowercase()
}
