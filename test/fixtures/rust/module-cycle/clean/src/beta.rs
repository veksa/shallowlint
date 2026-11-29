use crate::alpha::AlphaConfig;

pub const BASE: u32 = 1;

// A type in a signature is no edge for the cycle: only values are.
pub fn scaled(config: &AlphaConfig) -> u32 {
    let _ = config;
    BASE
}
