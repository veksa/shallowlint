# A folder of scripts, not the library of that name the other project imports.
def build(name: str) -> str:
    return "docker build -t " + name
