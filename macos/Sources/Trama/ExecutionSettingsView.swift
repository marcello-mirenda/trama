import SwiftUI

struct ModelSettings: Codable, Equatable {
    var model = ""
    var effort = ""

    func summary(defaultModel: String) -> String {
        let id = model.trimmingCharacters(in: .whitespacesAndNewlines)
        let name = id.isEmpty ? defaultModel : id
        return effort.isEmpty ? name : "\(name) · \(effort)"
    }

    var valid: Bool {
        let id = model.trimmingCharacters(in: .whitespacesAndNewlines)
        return id.isEmpty || id.wholeMatch(of: #/[a-zA-Z0-9][a-zA-Z0-9._:\/@+\[\]-]{0,255}/#) != nil
    }
}

struct ReviewGoModels: Codable, Equatable {
    var correctness = ModelSettings()
    var testCoverage = ModelSettings()
}

struct ExecutionSettings: Codable, Equatable {
    var primary = ModelSettings()
    var subagents = ModelSettings()
    var reviewGo = ReviewGoModels()

    var valid: Bool {
        primary.valid && subagents.valid && reviewGo.correctness.valid && reviewGo.testCoverage.valid
    }
}

struct ExecutionProfile: Codable, Equatable {
    var codex = ExecutionSettings()
    var claude = ExecutionSettings()

    subscript(agent: String) -> ExecutionSettings {
        get { agent == "claude" ? claude : codex }
        set {
            if agent == "claude" { claude = newValue } else { codex = newValue }
        }
    }
}

struct ExecutionSettingsEditor: View {
    @Environment(\.dismiss) private var dismiss
    @State private var settings: ExecutionSettings
    @State private var saving = false
    @State private var error: String?
    let agent: String
    let showsReviewers: Bool
    let reviewersOnly: Bool
    let apply: ((ExecutionSettings) -> Void)?
    let save: (ExecutionSettings) async throws -> Void

    init(agent: String, settings: ExecutionSettings, showsReviewers: Bool, reviewersOnly: Bool = false,
         apply: ((ExecutionSettings) -> Void)? = nil, save: @escaping (ExecutionSettings) async throws -> Void) {
        self.agent = agent
        self.showsReviewers = showsReviewers
        self.reviewersOnly = reviewersOnly
        self.apply = apply
        self.save = save
        _settings = State(initialValue: settings)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(reviewersOnly ? "Review Go Changes models" : "\(agent == "claude" ? "Claude Code" : "Codex") models")
                .font(TramaTheme.emphasis)
            if !reviewersOnly {
                ModelSettingsRow(title: "Primary agent", agent: agent, primary: true,
                                 defaultModel: "Provider default", settings: $settings.primary)
                ModelSettingsRow(title: "Subagents", agent: agent, defaultModel: "Inherit", settings: $settings.subagents)
                Text(agent == "claude"
                     ? "The selected subagent model applies to delegated agents, including Explore and Plan. Forks inherit the parent model."
                     : "The subagent model and reasoning are defaults. A custom role can override them.")
                    .font(TramaTheme.font)
                    .foregroundStyle(TramaTheme.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if showsReviewers {
                if !reviewersOnly { TramaDivider() }
                Text("Review Go Changes").font(TramaTheme.emphasis)
                ModelSettingsRow(title: "Correctness reviewer", agent: "codex",
                                 defaultModel: "Inherit", settings: $settings.reviewGo.correctness)
                ModelSettingsRow(title: "Test coverage reviewer", agent: "codex",
                                 defaultModel: "Inherit", settings: $settings.reviewGo.testCoverage)
            }
            if let error {
                Label(error, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(TramaTheme.failure)
            }
            HStack {
                Button("Cancel") { dismiss() }
                    .keyboardShortcut(.cancelAction)
                Spacer()
                Button(saving ? "Saving…" : "Save as project default") {
                    saving = true
                    error = nil
                    Task {
                        defer { saving = false }
                        do {
                            try await save(settings)
                            apply?(settings)
                            dismiss()
                        } catch {
                            self.error = error.localizedDescription
                        }
                    }
                }
                .disabled(!settings.valid)
                if let apply {
                    Button("Apply to task") {
                        apply(settings)
                        dismiss()
                    }
                    .keyboardShortcut(.defaultAction)
                    .disabled(!settings.valid)
                }
            }
        }
        .padding(22)
        .frame(width: 650)
        .background(TramaTheme.canvas)
        .disabled(saving)
        .interactiveDismissDisabled(saving)
    }
}

private struct ModelSettingsRow: View {
    let title: String
    let agent: String
    var primary = false
    let defaultModel: String
    @Binding var settings: ModelSettings

    private var suggestions: [String] {
        agent == "claude"
            ? ["opus", "sonnet", "haiku", "fable"]
            : ["gpt-6.3-astra", "gpt-6.2-sol", "gpt-6-luna", "gpt-6.1-terra"]
    }

    private var efforts: [String] {
        if agent == "codex" { return ["none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra", "persistent"] }
        return ["low", "medium", "high", "xhigh", "max"] + (primary ? ["ultracode"] : [])
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title).font(TramaTheme.font)
            HStack(spacing: 8) {
                TextField("Model", text: $settings.model, prompt: Text(defaultModel))
                    .textFieldStyle(.roundedBorder)
                    .accessibilityLabel("\(title) model")
                Menu {
                    Button(defaultModel) { settings.model = "" }
                    Divider()
                    ForEach(suggestions, id: \.self) { model in
                        Button(model) { settings.model = model }
                    }
                } label: {
                    Image(systemName: "chevron.down")
                }
                .help("Choose a suggested model")
                .accessibilityLabel("\(title) suggested models")
                .fixedSize()
                Picker("Reasoning", selection: $settings.effort) {
                    Text("Default").tag("")
                    ForEach(efforts, id: \.self) { Text($0).tag($0) }
                }
                .fixedSize()
                .accessibilityLabel("\(title) reasoning")
            }
            if !settings.valid {
                Text("Use a valid model name, alias or provider model ID (up to 256 characters).")
                    .font(TramaTheme.font).foregroundStyle(TramaTheme.warning)
            }
        }
    }
}
