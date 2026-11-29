package demo.control

import demo.engine.Engine
import demo.engine.Meter
import demo.plan.Plan

fun steer(engine: Engine, gauge: Engine.Gauge, plan: Plan) {
    engine.speed = 3
    engine.load = 2
    gauge.level = 1
    plan.steps = 4
    val meter = Meter(1)
    meter.value = 2
}
