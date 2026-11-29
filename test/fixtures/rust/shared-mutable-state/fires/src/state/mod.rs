// Globals the rest of the code changes and reads behind each other's backs: a `static mut`, and statics a lock or
// an atomic lets anyone change.
use std::sync::atomic::{AtomicU32, Ordering};
use std::sync::Mutex;

pub static mut COUNTER: u32 = 0;
pub static HOOKS: Mutex<Vec<String>> = Mutex::new(Vec::new());
pub static TICKS: AtomicU32 = AtomicU32::new(0);
pub const LIMIT: u32 = 3;

pub fn bump() {
    unsafe {
        COUNTER += 1;
    }
    TICKS.fetch_add(1, Ordering::Relaxed);
}
