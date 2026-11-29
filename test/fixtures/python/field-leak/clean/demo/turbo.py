from demo.engine import Engine, _registry


# A subclass reaches the fields it inherits from inside: they are its own.
class Turbo(Engine):
    def boost(self) -> int:
        self._speed = self._speed * 2
        return _registry.get("turbo", self._speed)


class Racer(Engine):
    def __init__(self) -> None:
        super().__init__()
        self._speed = 10
