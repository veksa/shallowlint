// A struct with behaviour: writing into the one an engine holds changes the engine's state.
struct Plan {
    var steps: Int

    func describe() -> String {
        "\(steps) steps"
    }
}

final class Planner {
    var plan = Plan(steps: 1)

    func advance() {
        plan.steps += 1
    }
}

func report(engine: Engine) -> Int {
    engine.load + engine.id
}
