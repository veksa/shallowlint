from abc import ABC, abstractmethod
from dataclasses import dataclass, field
from enum import Enum
from typing import NamedTuple, Protocol, TypedDict


class Store(Protocol):
    def get(self, key: str) -> bytes: ...


class Sink(ABC):
    @abstractmethod
    def put(self, data: bytes) -> None: ...


@dataclass
class Shape:
    width: int
    tags: list[str] = field(default_factory=list)


class Pair(NamedTuple):
    left: int
    right: int


class Wire(TypedDict):
    id: int


class Level(Enum):
    LOW = 1
    HIGH = 2


MAX_SIZE = 10
_cache: dict[str, int] = {}
