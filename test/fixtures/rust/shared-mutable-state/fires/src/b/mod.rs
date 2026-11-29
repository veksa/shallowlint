use crate::state::{COUNTER, HOOKS, LIMIT, TICKS};
use std::sync::atomic::Ordering;

pub fn b() -> u32 {
    let counter = unsafe { COUNTER };
    counter + HOOKS.lock().unwrap().len() as u32 + TICKS.load(Ordering::Relaxed) + LIMIT
}
