use crate::error::Error;
use crate::shapes::Shape;

pub struct Store {
    items: Vec<Shape>,
}

impl Store {
    pub fn new() -> Self {
        Store { items: Vec::new() }
    }

    pub fn add(&mut self, shape: Shape) -> Result<usize, Error> {
        if self.items.len() >= crate::LIMIT {
            return Err(Error::Full);
        }
        self.items.push(shape);
        Ok(self.items.len())
    }
}
