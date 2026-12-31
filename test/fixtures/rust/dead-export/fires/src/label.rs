// `{{` is a brace of the text: nothing names this constant.
pub const ESCAPED: &str = "guests";

// `{SHADOWED}` prints the argument of that name.
pub const SHADOWED: usize = 1;

// Braces in text that no format macro reads are only text.
pub const PLAIN: &str = "door";

pub fn label(name: &str) -> String {
    let template = "{PLAIN}";
    format!("{{ESCAPED}} {SHADOWED} {name} {}", template, SHADOWED = 2)
}
