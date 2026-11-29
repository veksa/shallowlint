import XCTest
@testable import Demo

final class GreeterTests: XCTestCase {
    func testGreetsPolitely() {
        XCTAssertEqual(politeGreeter().greet("Ann"), "Good day, Ann")
    }
}
