import XCTest

final class StoreTests: XCTestCase {
    func testReset() {
        let store = Store()
        store.count = 2
        store.reset()
        XCTAssertEqual(store.count, 0)
    }
}
