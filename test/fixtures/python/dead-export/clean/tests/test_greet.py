from demo.greet import polite_greeter


def test_greets_politely() -> None:
    assert polite_greeter().greet("Ann") == "Good day, Ann"
