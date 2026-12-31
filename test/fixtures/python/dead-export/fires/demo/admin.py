from demo.greet import polite_greeter


def make_panel() -> dict[str, str]:
    return {"/admin": polite_greeter().greet("admin")}


panel = make_panel()
old_panel = "demo.admin:gone"
