//! A module of the crate named tests, not the crate's tests: its code counts.
use crate::engine::Engine;

pub fn reset(engine: &mut Engine) {
    engine.speed = 0;
}
