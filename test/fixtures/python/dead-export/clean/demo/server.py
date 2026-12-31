from demo.greet import polite_greeter


def make() -> dict[str, str]:
    return {"/": polite_greeter().greet("web")}


# Only the image's command names it: `uvicorn demo.server:api`.
api = make()
