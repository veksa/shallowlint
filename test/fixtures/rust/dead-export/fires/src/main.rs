use demo::greet::{polite_greeter, Greeter};
use demo::label::label;

// The entry: `main` starts the program.
fn main() {
    let greeter = polite_greeter();
    println!("{}", greeter.greet("world"));
    println!("{}", label("Ann"));
}
