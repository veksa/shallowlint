use demo::greet::{polite_greeter, Greeter};
use demo::label::label;
use demo::message::{message, wait};
use demo::view::View;

// The entry: `main` starts the program.
#[tokio::main]
async fn main() {
    let greeter = polite_greeter();
    println!("{}", View.render(&greeter.greet("world")));
    println!("{}", label("Ann", 0.5));
    println!("{}", message(1));
    wait(tokio::sync::mpsc::channel(1).1).await;
}
