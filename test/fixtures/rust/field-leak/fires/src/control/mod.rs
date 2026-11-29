use crate::engine::meter::Reading;
use crate::engine::{Account, Engine, Gauge};

pub fn steer(engine: &mut Engine, gauge: &mut Gauge, account: &mut Account) {
    engine.speed = 3;
    engine.load = 2;
    gauge.level += 1;
    account.balance = 0;
}

/// `load` is open to the crate only: reading it from several modules makes it an interface nobody designed.
/// `speed` is `pub`, handed out on purpose: reading it is the engine's API.
pub fn watch(engine: &Engine) -> u32 {
    engine.load + engine.load + engine.speed
}

/// A record written from outside its folder.
pub fn calibrate(reading: &mut Reading) {
    reading.unit = 2;
}
