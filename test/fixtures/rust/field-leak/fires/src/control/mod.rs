use crate::engine::{Account, Engine, Gauge};

pub fn steer(engine: &mut Engine, gauge: &mut Gauge, account: &mut Account) {
    engine.speed = 3;
    engine.load = 2;
    gauge.level += 1;
    account.balance = 0;
}
