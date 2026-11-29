use crate::state::{bump, count, LIMIT};

pub fn a() -> u32 {
    bump();
    count() + LIMIT
}
