from dataclasses import dataclass
from enum import Enum
from typing import NamedTuple


def parse(text: str) -> str:
    return text.strip()


def format(value: int) -> str:
    return str(value)


def load(name: str) -> int:
    return len(name)


def save(name: str) -> bool:
    return bool(name)


# Data shapes and enums are what the caller passes in and gets back: knowing them is knowing the data.
@dataclass
class Request:
    name: str


class Reply(NamedTuple):
    size: int


@dataclass(frozen=True)
class Options:
    verbose: bool


class Level(Enum):
    LOW = 1
    HIGH = 2


class Mode(Enum):
    READ = 1
    WRITE = 2
