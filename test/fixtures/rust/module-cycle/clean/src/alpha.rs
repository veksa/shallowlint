pub struct AlphaConfig {
    pub scale: u32,
}

pub fn alpha_default() -> u32 {
    crate::beta::BASE + 1
}
