// State its own module keeps: others reach it only through functions.
use std::sync::atomic::{AtomicU32, Ordering};

static COUNTER: AtomicU32 = AtomicU32::new(0);
static mut SEEN: u32 = 0;

pub fn bump() {
    COUNTER.fetch_add(1, Ordering::Relaxed);
    unsafe {
        SEEN += 1;
    }
}

pub fn count() -> u32 {
    COUNTER.load(Ordering::Relaxed)
}

// Values nothing changes once they are built.
pub const LIMIT: u32 = 3;
pub static NAME: &str = "demo";
