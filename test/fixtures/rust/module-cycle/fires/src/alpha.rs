// Rust runs no module code on load: every cycle is lazy, a warning.
pub fn alpha_default() -> u32 {
    crate::beta::BASE + 1
}
