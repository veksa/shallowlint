import atexit


def part() -> None:
    print("bye")


atexit.register(part)
