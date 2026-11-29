import Foundation

final class Bridge: NSObject {
    private let store: Store

    init(store: Store) {
        self.store = store
        super.init()
    }

    func send() -> Int {
        store.count.doubled
    }
}
