from __future__ import annotations

from typing import TYPE_CHECKING

from . import kinds
from .kinds import MAX_SIZE, Level

if TYPE_CHECKING:
    from .kinds import Store


class RunQueue:
    limit: int = MAX_SIZE

    def __init__(self, store: Store) -> None:
        self.store = store
        self._items: list[bytes] = []
        self.__secret = 0

    @property
    def size(self) -> int:
        return len(self._items)

    @staticmethod
    def make(store: Store) -> RunQueue:
        return RunQueue(store)

    def push(self, key: str) -> Level:
        self._items.append(self.store.get(key))
        self.__secret += 1
        return kinds.Level.HIGH if self.size > self.limit else Level.LOW


def make(store: Store) -> RunQueue:
    return RunQueue.make(store)


def _helper() -> int:
    from .report import show

    return show(1)
