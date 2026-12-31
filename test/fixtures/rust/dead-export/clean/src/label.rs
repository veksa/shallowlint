use std::fmt::Write;

// Constants a format string takes from the code around it: a value, a width, a precision.
pub const TITLE: &str = "guests";
pub const WIDTH: usize = 12;
pub const PLACES: usize = 2;
pub const MARK: char = '*';
pub const LONGEST: usize = 100;
pub const EXPECTED: &str = "a name";
pub const SOURCE: &str = "door";
pub const PREFIX: &str = "demo";

// A macro of the repository that hands its text on to a format macro.
macro_rules! note {
    ($($text:tt)*) => { eprintln!($($text)*) };
}

pub fn label(name: &str, share: f64) -> String {
    let mut text = format!("{TITLE:?}: {name:>WIDTH$}, {share:.PLACES$}");
    write!(text, r#" "{MARK}""#).unwrap();
    assert!(name.len() < 100, "\u{2014} longer than {LONGEST}: {name}");
    assert_ne!("", name, "expected {EXPECTED}");
    log::info!(target: "door", count = 1, "{{guests}} from {SOURCE}");
    note!("{PREFIX}: {text}");
    text
}
