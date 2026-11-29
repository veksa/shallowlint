use crate::state::{count, NAME};

pub fn b() -> u32 {
    count() + NAME.len() as u32
}
