from demo_kit.text import slug


def link(name: str) -> str:
    return "/" + slug(name)
