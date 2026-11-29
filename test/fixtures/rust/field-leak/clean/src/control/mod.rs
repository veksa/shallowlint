use crate::engine::{Badge, Dial, Engine, Meter, Point, Port, Settings};

pub struct Cursor {
    at: Point,
}

impl Cursor {
    /// A value kept in a field of `self` is the cursor's own state.
    pub fn shift(&mut self) {
        self.at.x += 1;
    }
}

pub fn steer(engine: &mut Engine, point: Point) -> i32 {
    engine.set_speed(3);
    let mut settings = Settings { verbose: false };
    settings.verbose = true;
    let mut copy = point;
    copy.y = 2;
    point.x + copy.y + i32::from(settings.verbose)
}

/// A clone and a by-value parameter are the function's own values: setting them builds them.
pub fn preset(dial: &Dial, mut fresh: Dial) -> (Dial, Dial) {
    let mut copy = dial.clone();
    copy.level = 3;
    fresh.level = 4;
    (copy, fresh)
}

/// A field nothing changes after the port is built.
pub fn send(port: &Port) -> u32 {
    port.handle + port.handle
}

/// Reads of `pub` fields, and of a record's fields, are the types' API.
pub fn glance(meter: &Meter, badge: &mut Badge) -> u32 {
    badge.id = meter.reading;
    meter.reading + badge.id + badge.name.len() as u32
}
