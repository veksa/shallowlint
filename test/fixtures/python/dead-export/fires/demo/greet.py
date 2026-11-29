from abc import ABC, abstractmethod


class Greeter(ABC):
    @abstractmethod
    def greet(self, name: str) -> str: ...


class PoliteGreeter(Greeter):
    def greet(self, name: str) -> str:
        return f"Good day, {name}"


def polite_greeter() -> Greeter:
    return PoliteGreeter()


# Only the test calls it: a test does not keep code alive.
def whisper(name: str) -> str:
    return name.lower()
