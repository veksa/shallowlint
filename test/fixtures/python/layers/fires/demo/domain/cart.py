from demo.data.store import load
from demo.ui import screen


def total():
    return len(load()) + len(screen.ACCENT)
