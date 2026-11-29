mod cli;

use demo_core::shapes::{Measured, Shape};
use demo_core::Store;

fn main() {
    let mut store = Store::new();
    let shape = Shape::unit();
    println!("{}", shape.doubled());
    let _ = store.add(shape);
    cli::run();
}
