/// A record: every field is `pub`, so it is shared by the files of its folder, `engine`, and no further.
pub struct Reading {
    pub value: u32,
    pub unit: u32,
}

impl Reading {
    pub fn scaled(&self) -> u32 {
        self.value * self.unit
    }
}
