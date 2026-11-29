from demo import state
from demo.state import Registry, seen


def a():
    state.hooks["x"] = 1
    seen.append("a")
    Registry.active = "a"
    return state.counter
