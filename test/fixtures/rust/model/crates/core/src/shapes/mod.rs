mod area;

use serde::Serialize;

/// Something with an area.
pub trait Measured {
    fn area(&self) -> f64;
    fn doubled(&self) -> f64 {
        self.area() * 2.0
    }
}

#[derive(Clone, Debug, Serialize)]
pub struct Shape {
    pub(crate) side: f64,
    pub(super) name: String,
    sides: u8,
}

impl Shape {
    pub const UNIT: f64 = 1.0;

    pub fn unit() -> Shape {
        Shape { side: Self::UNIT, name: String::from("unit"), sides: 4 }
    }

    pub fn sides(&self) -> u8 {
        self.sides
    }
}

pub enum Kind {
    Square,
    Polygon { sides: u8 },
}

#[repr(C)]
pub union Bits {
    pub int: u32,
    pub float: f32,
}
