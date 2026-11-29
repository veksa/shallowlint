// Methods of a type declared in another file attach to it.
use super::{Measured, Shape};

impl Shape {
    pub fn area(&self) -> f64 {
        self.side * self.side
    }
}

impl Measured for Shape {
    fn area(&self) -> f64 {
        Shape::area(self)
    }
}
