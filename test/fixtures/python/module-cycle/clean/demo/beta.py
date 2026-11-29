class Beta:
    def __init__(self, base: int) -> None:
        self.base = base

    def scaled(self) -> int:
        # An import inside a function runs when it is called, after both modules are loaded.
        from demo.alpha import AlphaConfig

        return AlphaConfig(self.base).size
