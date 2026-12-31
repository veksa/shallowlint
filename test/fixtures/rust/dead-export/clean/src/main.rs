use demo::greet::{polite_greeter, Greeter};
use demo::label::label;
use demo::message::{message, wait};
use demo::view::View;
use demo::wire::encode;

// The entry: `main` starts the program.
#[tokio::main]
async fn main() {
    let greeter = polite_greeter();
    println!("{}", View.render(&greeter.greet("world")));
    println!("{}", label("Ann", 0.5));
    println!("{}", message(1));
    println!("{}", encode(1).0.len());
    wait(tokio::sync::mpsc::channel(1).1).await;
}
