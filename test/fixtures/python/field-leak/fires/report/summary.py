from demo.engine import _registry


def summary() -> str:
    return ", ".join(sorted(_registry))
