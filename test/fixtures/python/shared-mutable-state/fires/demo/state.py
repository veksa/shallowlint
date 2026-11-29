"""Globals the rest of the code changes and reads behind each other's backs."""

from typing import Final

counter = 0
hooks: dict = {}
seen = []
LIMIT: Final = 3


def bump():
    global counter
    counter += 1


class Registry:
    active = None
