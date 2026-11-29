class Engine:
    def __init__(self) -> None:
        self.speed = 0
        self._load = 0
        self.__ticks = 0

    def tick(self) -> None:
        self.__ticks += 1
        self.speed += 1

    # A nested class is an owner of its own: its state leaks even though Engine's other fields stay inside.
    class Gauge:
        def __init__(self, level: int) -> None:
            self.level = level

        def bump(self) -> None:
            self.level += 1


# A check in __init__ is constructor logic: Meter guards its value, so it is not a data shape.
class Meter:
    def __init__(self, value: int) -> None:
        if value < 0:
            raise ValueError(value)
        self.value = value


# A module-level private name: other packages ask for a public one.
_registry: dict[str, int] = {}
