struct AlphaConfig {
    let size: Int
}

func alpha(_ beta: Beta) -> Int { beta.base + 1 }

// Each file's private constant of one name is its own: no edge between the folders.
private let responseTimeout = 5

func alphaWait() -> Int { responseTimeout }
