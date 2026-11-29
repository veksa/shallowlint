pub struct Engine {
    pub speed: u32,
    pub(crate) load: u32,
    ticks: u32,
}

impl Engine {
    pub fn new() -> Self {
        Engine { speed: 0, load: 0, ticks: 0 }
    }

    pub fn tick(&mut self) {
        self.ticks += 1;
        self.speed += 1;
    }
}

/// A gauge with behaviour: its level is its state, kept by its own methods.
pub struct Gauge {
    pub level: u32,
}

impl Gauge {
    pub fn bump(&mut self) {
        self.level += 1;
    }
}
