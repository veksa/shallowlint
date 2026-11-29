from demo import state
from demo.state import LIMIT, Registry, seen


def b():
    return state.counter + len(state.hooks) + LIMIT + len(seen) + (1 if Registry.active else 0)
