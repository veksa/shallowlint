// `title:` is a field of the macro's grammar and `.title` a class in it: neither is this function.
pub fn title() -> &'static str {
    "guests"
}

// Text is not a name.
pub const KIND: &str = "kind";

// Only the macro in a test names it.
pub fn sample() -> u32 {
    1
}

macro_rules! page {
    ($($body:tt)*) => { stringify!($($body)*).to_string() };
}

pub fn message(name: &str) -> String {
    page! { { title: name, "KIND": "door", style: { .title { width: 10 } } } }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn counts() {
        page!({ "count": sample() });
    }
}
