pub fn total() -> usize {
    crate::data::load().len() + crate::ui::ACCENT.len()
}
