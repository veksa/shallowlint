from demo.state import LIMIT, NAMES, Registry, bump, count


def a():
    bump()
    return count() + LIMIT + len(NAMES) + Registry.ID
