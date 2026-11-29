from demo.tools import close, format, load, lock, open, parse, save, unlock


def main() -> None:
    name = parse(" a ")
    print(format(load(name)), save(name), open(name), close(name), lock(name), unlock(name))
