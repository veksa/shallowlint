def parse(text: str) -> str:
    return text.strip()


def format(value: int) -> str:
    return str(value)


def load(name: str) -> int:
    return len(name)


def save(name: str) -> bool:
    return bool(name)


def open(name: str) -> str:
    return name.upper()


def close(name: str) -> str:
    return name.lower()


def lock(name: str) -> str:
    return name[::-1]


def unlock(name: str) -> str:
    return name[0]
