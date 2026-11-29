pub struct Item {
    pub id: String,
}

pub fn total() -> usize {
    crate::data::load().len()
}
