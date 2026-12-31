def slug(value: str) -> str:
    return clean(value).replace(" ", "-")


def clean(value: str) -> str:
    return value.strip().lower()


def title(value: str) -> str:
    return value.title()
