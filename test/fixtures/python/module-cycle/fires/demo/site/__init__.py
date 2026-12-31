def title() -> str:
    return pages.HOME


# The package imports its own submodule, which imports the package back.
from . import pages
