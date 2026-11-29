use demo::greet::whisper;

#[test]
fn whispers() {
    assert_eq!(whisper("HI"), "hi");
}
