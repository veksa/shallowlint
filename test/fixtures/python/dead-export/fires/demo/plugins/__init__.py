import importlib

NAMES = ["hello", "bye"]


# Each plugin is loaded by a name built at run time: nothing imports its module, yet what it defines is read.
def enabled() -> list[str]:
    out = []
    for name in NAMES:
        module = importlib.import_module(f"{__name__}.{name}")
        if getattr(module, "ENABLED", False):
            out.append(module.PLUGIN)
    return out
