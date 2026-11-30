// A type in a signature is no edge for the cycle: only values are.
final class Beta {
    let base: Int

    init(base: Int) {
        self.base = base
    }

    func scaled(_ config: AlphaConfig) -> Int { base }
}

private let responseTimeout = 10

func betaWait() -> Int { responseTimeout }
