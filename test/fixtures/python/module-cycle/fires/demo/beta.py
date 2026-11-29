from demo import alpha


class Beta:
    base = 1

    @staticmethod
    def twice() -> int:
        return alpha.ALPHA_DEFAULT * 2


TWICE = alpha.ALPHA_DEFAULT * 2
