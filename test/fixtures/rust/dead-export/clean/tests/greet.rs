use demo::greet::polite_greeter;

#[test]
fn greets_politely() {
    assert_eq!(polite_greeter().greet("Ann"), "Good day, Ann");
}
