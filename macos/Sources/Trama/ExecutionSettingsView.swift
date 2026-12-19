import SwiftUI
import Security

struct ModelSettings: Codable, Equatable {
    var model = ""
    var effort = ""

    func summary(defaultModel: String) -> String {
        let id = model.trimmingCharacters(in: .whitespacesAndNewlines)
        let name = id.isEmpty ? defaultModel : id
        return effort.isEmpty ? name : "\(name) · \(effort)"
    }
}

struct ReviewGoModels: Codable, Equatable {
    var correctness = ModelSettings()
    var testCoverage = ModelSettings()
}

struct ExecutionSettings: Codable, Equatable {
    var automatic: Bool?
    static let routed = ExecutionSettings(automatic: true)

    static func forAgent(_ agent: String) -> ExecutionSettings? {
        agent == "codex" || agent == "claude" ? .routed : nil
    }

    var primary = ModelSettings()
    var subagents = ModelSettings()
    var reviewGo = ReviewGoModels()
}

struct ModelRoutingStatus: Decodable {
    let configured: Bool
}

// The credential is stored only in the macOS Keychain and in the daemon's memory.
enum TypeSafeCredential {
    private static let query: [String: Any] = [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: "Trama.TypeSafe",
        kSecAttrAccount as String: "api-key"
    ]

    static func read() -> String? {
        var attributes = query
        attributes[kSecReturnData as String] = true
        attributes[kSecMatchLimit as String] = kSecMatchLimitOne
        var result: CFTypeRef?
        guard SecItemCopyMatching(attributes as CFDictionary, &result) == errSecSuccess,
              let data = result as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    static func save(_ key: String) throws {
        if key.isEmpty {
            let status = SecItemDelete(query as CFDictionary)
            if status != errSecSuccess && status != errSecItemNotFound { throw KeychainError(status: status) }
            return
        }
        let data = Data(key.utf8)
        var status = SecItemUpdate(query as CFDictionary, [kSecValueData as String: data] as CFDictionary)
        if status == errSecItemNotFound {
            var attributes = query
            attributes[kSecValueData as String] = data
            status = SecItemAdd(attributes as CFDictionary, nil)
        }
        guard status == errSecSuccess else { throw KeychainError(status: status) }
    }

    private struct KeychainError: LocalizedError {
        let status: OSStatus
        var errorDescription: String? {
            SecCopyErrorMessageString(status, nil) as String? ?? "Could not update the TypeSafe credential."
        }
    }
}

struct ModelRoutingEditor: View {
    @Environment(\.dismiss) private var dismiss
    @State private var key = ""
    @State private var saving = false
    @State private var error: String?
    let configured: Bool
    let save: (String) async throws -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Automatic model routing").font(TramaTheme.emphasis)
            Label(configured ? "Jev · API key configured" : "Jev · API key required",
                  systemImage: configured ? "checkmark.circle" : "key")
                .foregroundStyle(configured ? TramaTheme.success : TramaTheme.muted)
            Text("Jev selects a model for each task from the chosen agent’s model catalog and provides a routing tool for delegated assignments. If routing is unavailable, the agent uses its own defaults.")
                .foregroundStyle(TramaTheme.muted)
                .fixedSize(horizontal: false, vertical: true)
            Text("Task objectives and delegated prompts are sent to TypeSafe for model selection. Your API key is stored in the macOS Keychain.")
                .foregroundStyle(TramaTheme.muted)
                .fixedSize(horizontal: false, vertical: true)
            SecureField("TypeSafe API key", text: $key)
                .textFieldStyle(.roundedBorder)
            Link("Manage TypeSafe API keys", destination: URL(string: "https://console.typesafe.ai")!)
            if let error {
                Label(error, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(TramaTheme.failure)
            }
            HStack {
                if configured {
                    Button("Remove key", role: .destructive) { update("") }
                }
                Spacer()
                Button("Cancel") { dismiss() }
                    .keyboardShortcut(.cancelAction)
                Button(saving ? "Saving…" : "Save key") { update(key.trimmingCharacters(in: .whitespacesAndNewlines)) }
                    .keyboardShortcut(.defaultAction)
                    .disabled(key.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
        .padding(22)
        .frame(width: 520)
        .background(TramaTheme.canvas)
        .disabled(saving)
        .interactiveDismissDisabled(saving)
    }

    private func update(_ value: String) {
        saving = true
        error = nil
        Task {
            defer { saving = false }
            do {
                try await save(value)
                dismiss()
            } catch {
                self.error = error.localizedDescription
            }
        }
    }
}
