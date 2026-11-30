import SwiftUI

// Reached only through `.buttonStyle(.card(radius:))` and `.buttonStyle(.plainCard)`: the static members of an
// extension that pins `Self` to the style are the style's.
struct CardButtonStyle: ButtonStyle {
    let radius: Double

    func makeBody(configuration: Configuration) -> some View {
        configuration.label.cornerRadius(radius)
    }
}

extension ButtonStyle where Self == CardButtonStyle {
    static func card(radius: Double) -> CardButtonStyle { CardButtonStyle(radius: radius) }
}

struct PlainCardStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View { configuration.label }
}

extension ButtonStyle where Self == PlainCardStyle {
    static var plainCard: Self { Self() }
}

struct CardScreen: View {
    var body: some View {
        VStack {
            Button("Go") {}.buttonStyle(.card(radius: 8))
            Button("Stay") {}.buttonStyle(.plainCard)
        }
    }
}
