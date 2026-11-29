from demo import RunQueue


def test_size() -> None:
    assert RunQueue.make(None).size == 0
