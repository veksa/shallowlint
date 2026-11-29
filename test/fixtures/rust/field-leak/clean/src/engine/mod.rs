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

/// A meter keeps its count to itself; its reading is `pub`, handed out on purpose.
pub struct Meter {
    pub reading: u32,
    count: u32,
}

impl Meter {
    pub fn record(&mut self, value: u32) {
        self.reading = value;
        self.count += 1;
    }
}

/// Built once and never changed after: Rust has no readonly field, so the code says it, and the crate reads its
/// `handle` like a getter.
pub struct Port {
    pub(crate) handle: u32,
    opened: bool,
}

impl Port {
    pub fn open(handle: u32) -> Self {
        Port { handle, opened: true }
    }

    pub fn is_open(&self) -> bool {
        self.opened
    }
}

/// A record: every field is `pub`, so the type is exposed as its fields, whatever methods it has; the files of its
/// folder share it.
#[derive(Clone, PartialEq, Eq)]
pub struct Badge {
    pub id: u32,
    pub name: String,
}

impl Badge {
    pub fn new(id: u32, name: String) -> Self {
        Badge { id, name }
    }

    pub fn label(&self) -> String {
        format!("{}:{}", self.id, self.name)
    }
}
