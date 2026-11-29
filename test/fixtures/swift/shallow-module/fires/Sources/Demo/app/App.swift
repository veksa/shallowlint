func runApp() {
    let name = parse(" a ")
    print(format(load(name)), save(name), open(name), close(name), lock(name), unlock(name) as Any)
}
