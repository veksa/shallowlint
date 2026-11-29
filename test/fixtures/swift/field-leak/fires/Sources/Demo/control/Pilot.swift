func steer(engine: Engine, gauge: Engine.Gauge, throttle: Throttle, planner: Planner) {
    engine.speed = 3
    engine.load = 2
    engine.onStop = { print("stopped") }
    gauge.level = 1
    throttle.position = 4
    planner.plan.steps = 5
}

// `load` is a `var`: reading it from several modules makes the engine's state an interface nobody designed.
func watch(engine: Engine) -> Int {
    engine.load + engine.load + engine.id + engine.id
}
