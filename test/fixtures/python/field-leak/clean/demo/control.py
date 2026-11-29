from demo.engine import Engine, Mode, Options


def steer(engine: Engine) -> Mode:
    snapshot = Engine.Snapshot(1)
    snapshot.speed = engine.tick().speed
    options: Options = {"label": "a"}
    options["label"] = "b"
    return Mode.RUN
