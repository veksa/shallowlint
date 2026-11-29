from demo.engine import Engine, Meter
from demo.plan.plan import Plan


def steer(engine: Engine, gauge: Engine.Gauge, plan: Plan) -> None:
    engine.speed = 3
    engine._load = 2
    gauge.level = 1
    plan.steps = 4
    meter = Meter(1)
    meter.value = 2
