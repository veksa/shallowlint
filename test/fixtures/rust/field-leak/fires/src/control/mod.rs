use crate::engine::{Engine, Gauge};

pub fn steer(engine: &mut Engine, gauge: &mut Gauge) {
    engine.speed = 3;
    engine.load = 2;
    gauge.level += 1;
}
