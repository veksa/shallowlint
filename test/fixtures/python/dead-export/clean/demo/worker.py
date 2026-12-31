from demo.greet import polite_greeter


def drain() -> list[str]:
    return [polite_greeter().greet("queue")]


# The module is run by its name (`python -m demo.worker` in the compose file), so this code runs.
_done = drain()
