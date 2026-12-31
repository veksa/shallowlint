use demo::greet::{polite_greeter, Greeter};
use demo::label::label;
use demo::message::message;

// The entry: `main` starts the program.
fn main() {
    let greeter = polite_greeter();
    println!("{}", greeter.greet("world"));
    println!("{}", label("Ann"));
    println!("{}", message("Ann"));
}
