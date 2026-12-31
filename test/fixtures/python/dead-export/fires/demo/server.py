from demo.greet import polite_greeter


def make() -> dict[str, str]:
    return {"/": polite_greeter().greet("web")}


# The image's command takes `api` from this file and nothing else.
def make_old() -> dict[str, str]:
    return {}


api = make()
