from __future__ import annotations

from typing import TYPE_CHECKING

# An import only the type checker runs is no edge of the import-time graph.
if TYPE_CHECKING:
    from demo.beta import Beta


class AlphaConfig:
    def __init__(self, size: int) -> None:
        self.size = size


def alpha(beta: Beta) -> int:
    return beta.base + 1
