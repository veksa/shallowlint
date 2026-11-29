func steer(engine: Engine) -> Mode {
    var snapshot = engine.tick()
    snapshot.speed = engine.runs
    let record = Record(label: "a")
    record.label = "b"
    return .run
}

func range(tank: Tank) -> Int {
    tank.capacity + tank.capacity
}
