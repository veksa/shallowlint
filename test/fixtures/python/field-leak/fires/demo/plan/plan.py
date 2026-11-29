from dataclasses import dataclass


@dataclass
class Plan:
    steps: int


# A subpackage is inside the package: it may use the package's private names.
def known() -> int:
    from demo.engine import _registry

    return len(_registry)
