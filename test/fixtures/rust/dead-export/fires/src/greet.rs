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

// Only the unit tests below call it: test code in a source file does not keep it alive either.
pub fn shout(name: &str) -> String {
    name.to_uppercase()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn shouts() {
        assert_eq!(shout("a"), "A");
    }
}

// Only a `#[cfg(test)]` helper outside the test module calls it: that is a test use, not none.
pub fn murmur(name: &str) -> String {
    format!("({name})")
}

#[cfg(test)]
pub fn murmured() -> String {
    murmur("a")
}
