// Stands in for an Expo module definition: a Prop closure sets the view's value from the prop.
func Prop(_ name: String, _ body: @escaping (Engine, Int) -> Void) {}

func defineEngineView() {
    Prop("throttle") { (engine: Engine, value: Int) in
        engine.throttle = value
    }
}
