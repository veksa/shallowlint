func steer(engine: Engine, gauge: Engine.Gauge, throttle: Throttle, planner: Planner) {
    engine.speed = 3
    engine.load = 2
    engine.onStop = { print("stopped") }
    gauge.level = 1
    throttle.position = 4
    planner.plan.steps = 5
}
