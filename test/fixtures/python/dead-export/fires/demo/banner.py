print("banner is loaded")


# It prints when it is loaded, yet a test imports it: a module, not a script, and only the test uses it.
def banner(name: str) -> str:
    return f"*** {name} ***"
