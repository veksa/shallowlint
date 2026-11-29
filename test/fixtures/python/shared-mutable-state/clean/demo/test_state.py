from demo import state


def test_reset():
    state.started = 0
    state.bump()
