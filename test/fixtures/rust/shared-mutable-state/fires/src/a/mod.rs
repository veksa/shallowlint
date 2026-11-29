use crate::state::{COUNTER, HOOKS, TICKS};
use std::sync::atomic::Ordering;

pub fn a() -> u32 {
    unsafe {
        COUNTER = 2;
    }
    HOOKS.lock().unwrap().push("a".into());
    TICKS.store(3, Ordering::Relaxed);
    0
}
