from demo.greet import Greeter


# Nothing names it, but it implements a live interface: something finds it by that interface.
class LoudGreeter(Greeter):
    def greet(self, name: str) -> str:
        return f"HELLO, {name}"
