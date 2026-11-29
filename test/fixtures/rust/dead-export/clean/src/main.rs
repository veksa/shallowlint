use demo::greet::{polite_greeter, Greeter};

// The entry: `main` starts the program.
fn main() {
    let greeter = polite_greeter();
    println!("{}", greeter.greet("world"));
}
