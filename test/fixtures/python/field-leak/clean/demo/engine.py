from dataclasses import dataclass
from enum import Enum
from typing import NamedTuple, TypedDict


class Engine:
    def __init__(self) -> None:
        self._speed = 0

    def tick(self) -> "Engine.Snapshot":
        self._speed += 1
        return Engine.Snapshot(self._speed)

    # A nested data class is judged by itself, not by the class around it.
    @dataclass
    class Snapshot:
        speed: int


class Mode(Enum):
    IDLE = 1
    RUN = 2


class Point(NamedTuple):
    x: int
    y: int


class Options(TypedDict):
    label: str


# A module-level private name is free to use inside its own package.
_registry: dict[str, int] = {}
