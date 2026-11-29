pub mod meter;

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
    bumps: u32,
}

impl Gauge {
    pub fn bump(&mut self) {
        self.level += 1;
        self.bumps += 1;
    }
}

/// Comparing and hashing an account by its fields does not make it a value: it has behaviour, and its balance is
/// its state.
#[derive(Debug, PartialEq, Eq, Hash)]
pub struct Account {
    pub balance: u32,
    id: u32,
}

impl Account {
    pub fn deposit(&mut self, amount: u32) {
        self.balance += amount;
    }

    pub fn id(&self) -> u32 {
        self.id
    }
}
