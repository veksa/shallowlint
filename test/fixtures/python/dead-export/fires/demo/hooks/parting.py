import atexit


def part() -> None:
    print("bye")


atexit.register(part)


def linger() -> None:
    print("still here")
