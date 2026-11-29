from demo.greet import whisper


def test_whispers() -> None:
    assert whisper("HI") == "hi"
