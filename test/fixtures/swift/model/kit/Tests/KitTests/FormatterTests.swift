import Kit
import XCTest

final class FormatterTests: XCTestCase {
    func testLabel() {
        XCTAssertEqual(Formatter().label(for: 2), "#2")
    }
}
