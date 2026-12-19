import Foundation

@MainActor
final class Daemon {
    let client: LocalClient
    private let process: Process
    private let input: FileHandle

    var isRunning: Bool { process.isRunning }

    private init(process: Process, input: FileHandle, client: LocalClient) {
        self.process = process
        self.input = input
        self.client = client
    }

    deinit {
        try? input.close()
    }

    static func start(executable: URL? = Bundle.main.url(forAuxiliaryExecutable: "tramad")) async throws -> Daemon {
        guard let executable, FileManager.default.isExecutableFile(atPath: executable.path) else {
            throw LocalError.missingDaemon
        }
        let input = Pipe()
        let output = Pipe()
        let process = Process()
        process.executableURL = executable
        process.standardInput = input
        process.standardOutput = output
        var environment = ProcessInfo.processInfo.environment
        var paths = (environment["PATH"] ?? "").split(separator: ":").map(String.init)
        for path in ["/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"] where !paths.contains(path) {
            paths.append(path)
        }
        environment["PATH"] = paths.joined(separator: ":")
        if let key = TypeSafeCredential.read() { environment["TYPESAFE_API_KEY"] = key }
        process.environment = environment
        let token = (0..<32).map { _ in String(format: "%02x", UInt8.random(in: .min ... .max)) }.joined()

        do {
            try process.run()
            try input.fileHandleForWriting.write(contentsOf: Data((token + "\n").utf8))
            let port = try await readPort(from: output.fileHandleForReading)
            return Daemon(process: process, input: input.fileHandleForWriting, client: LocalClient(port: port, token: token))
        } catch {
            try? input.fileHandleForWriting.close()
            if process.isRunning { process.terminate() }
            throw LocalError.startupFailed
        }
    }

    private nonisolated static func readPort(from output: FileHandle) async throws -> Int {
        defer { try? output.close() }
        var line = Data()
        for try await byte in output.bytes {
            if byte == 10 {
                let ready = try JSONDecoder().decode(Ready.self, from: line)
                if (1...65535).contains(ready.port) { return ready.port }
                break
            }
            line.append(byte)
            if line.count > 256 { break }
        }
        throw LocalError.startupFailed
    }

    private struct Ready: Decodable {
        let port: Int
    }
}
