package demo.control

import demo.engine.Engine
import demo.engine.Link
import demo.engine.Mode
import demo.engine.Record

fun steer(engine: Engine): Mode {
    val snapshot = Engine.Snapshot(1)
    snapshot.speed = engine.tick().speed
    val record = Record("a")
    record.label = "b"
    if (engine.rated < 0) return Mode.IDLE
    return Mode.RUN
}

suspend fun report(link: Link) {
    link.send("ready")
    link.emit(1)
}
