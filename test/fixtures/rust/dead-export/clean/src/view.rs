// The class a macro declares calls `padded`: a body that reads as items is read.
macro_rules! declare_view {
    ($($body:tt)*) => { $($body)* };
}

pub fn padded(text: &str) -> String {
    format!(" {text} ")
}

declare_view!(
    pub struct View;

    impl View {
        pub fn render(&self, text: &str) -> String {
            padded(text)
        }
    }
);
