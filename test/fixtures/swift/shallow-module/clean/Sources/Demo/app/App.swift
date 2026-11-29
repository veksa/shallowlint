func runApp() {
    let request = Request(name: parse(" a "))
    let reply = Reply(size: load(request.name))
    let options = Options(verbose: save(request.name))
    print(format(reply.size), options.verbose, Level.low, Mode.read)
}
