from abc import ABC, abstractmethod


class Greeter(ABC):
    @abstractmethod
    def greet(self, name: str) -> str: ...


# Only MORNING is read, but none of the names can go alone.
MORNING, DAY, EVENING = range(3)


class PoliteGreeter(Greeter):
    def greet(self, name: str) -> str:
        return f"Good day {MORNING}, {name}"


def polite_greeter() -> Greeter:
    return PoliteGreeter()
