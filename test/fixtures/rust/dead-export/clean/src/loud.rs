use crate::greet::Greeter;

// Nothing names it, but it implements a live trait: something finds it by that trait.
pub struct LoudGreeter;

impl Greeter for LoudGreeter {
    fn greet(&self, name: &str) -> String {
        format!("HELLO, {name}")
    }
}
