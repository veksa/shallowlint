// shallowlint-swift: the Swift frontend of shallowlint. It follows shallowlint's frontend protocol: it is given the
// repository root and the folders of the Swift projects to read (with a Package.swift, an Xcode project or a
// podspec), and prints one JSON model on stdout; logs go to stderr, and a failure is a non-zero exit.
//
//   shallowlint-swift --root <dir> --project <dir from the root>... [--files-from <file>|-] [--tests]
import Foundation
import ShallowlintSwift

let arguments = Array(CommandLine.arguments.dropFirst())
if arguments == ["--version"] {
    print("shallowlint-swift \(frontendVersion) (\(backend))")
    exit(0)
}
let options: Options
do {
    options = try parseOptions(arguments) {
        String(decoding: FileHandle.standardInput.readDataToEndOfFile(), as: UTF8.self)
    }
} catch {
    FileHandle.standardError.write(Data("shallowlint-swift: \(error)\n".utf8))
    exit(2)
}
let output = buildModel(options) { FileHandle.standardError.write(Data(($0 + "\n").utf8)) }
FileHandle.standardOutput.write(Data(output.utf8))
