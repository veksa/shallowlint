from demo.tools import Level, Mode, Options, Reply, Request, format, load, parse, save


def main() -> None:
    request = Request(parse(" a "))
    reply = Reply(load(request.name))
    options = Options(save(request.name))
    print(format(reply.size), options.verbose, Level.LOW, Mode.READ)
