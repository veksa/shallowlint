from abc import ABC, abstractmethod


class Greeter(ABC):
    @abstractmethod
    def greet(self, name: str) -> str: ...


class PoliteGreeter(Greeter):
    def greet(self, name: str) -> str:
        return f"Good day, {name}"


def polite_greeter() -> Greeter:
    return PoliteGreeter()
