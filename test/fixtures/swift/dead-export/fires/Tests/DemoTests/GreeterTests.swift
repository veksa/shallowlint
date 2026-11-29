import XCTest
@testable import Demo

final class GreeterTests: XCTestCase {
    func testWhispers() {
        XCTAssertEqual(whisper("HI"), "hi")
    }
}
