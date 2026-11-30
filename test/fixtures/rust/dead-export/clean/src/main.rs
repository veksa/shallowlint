use demo::greet::{polite_greeter, Greeter};
use demo::view::View;

// The entry: `main` starts the program.
fn main() {
    let greeter = polite_greeter();
    println!("{}", View.render(&greeter.greet("world")));
}
