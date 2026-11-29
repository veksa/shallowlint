import Kit
import SwiftUI

@main
struct DemoApp: App {
    @State private var store = Store()

    var body: some Scene {
        WindowGroup {
            CounterView(store: store)
        }
    }
}

struct CounterView: View {
    @Bindable var store: Store

    var body: some View {
        VStack {
            Text(Formatter.shared.label(for: store.count))
            Stepper("Count", value: $store.count)
            Button("Reset") { store.reset() }
        }
    }
}
