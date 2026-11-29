pub struct Engine {
    speed: u32,
    ticks: u32,
}

impl Engine {
    pub fn new() -> Self {
        Engine { speed: 0, ticks: 0 }
    }

    pub fn set_speed(&mut self, speed: u32) {
        self.speed = speed;
    }

    pub fn tick(&mut self) {
        self.ticks += 1;
        self.speed += 1;
    }
}

/// A value: compared and copied by its fields, which are what it is.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Point {
    pub x: i32,
    pub y: i32,
}

impl Point {
    pub fn moved(self, dx: i32) -> Point {
        Point { x: self.x + dx, y: self.y }
    }
}

/// Plain data with no methods: filling it in is building it.
pub struct Settings {
    pub verbose: bool,
}

/// A dial with behaviour: other modules change only copies of it they own.
#[derive(Clone)]
pub struct Dial {
    pub level: u32,
}

impl Dial {
    pub fn bump(&mut self) {
        self.level += 1;
    }
}
