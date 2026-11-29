from demo.greet import Greeter, polite_greeter


def run() -> None:
    greeter: Greeter = polite_greeter()
    print(greeter.greet("world"))


# The entry: the guard runs when the file is run as a script.
if __name__ == "__main__":
    run()
