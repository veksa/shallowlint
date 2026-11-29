"""State its own module keeps: others reach it only through functions."""

import time
from typing import Final

_counter = 0
_seen = []


def bump():
    global _counter
    _counter += 1
    _seen.append(_counter)


def count():
    return _counter


# Values nothing changes once they are built.
LIMIT: Final = 3
NAMES = ("a", "b")
started = time.time()


class Registry:
    ID = 1
