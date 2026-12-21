import SwiftUI

struct VerificationProfileEditor: View {
    @Environment(\.dismiss) private var dismiss
    @State private var profile: VerificationProfile
    @State private var saving = false
    @State private var error: String?
    let save: (VerificationProfile) async throws -> Void

    init(profile: VerificationProfile?, suggestions: [ProfileCheck], save: @escaping (VerificationProfile) async throws -> Void) {
        _profile = State(initialValue: profile ?? VerificationProfile(checks: suggestions))
        self.save = save
    }

    private var valid: Bool {
        profile.checks.allSatisfy {
            !$0.name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            $0.name.utf8.count <= 120 && !$0.command.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            $0.command.utf8.count <= 4096
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 15) {
            Text("Verification profile").font(TramaTheme.emphasis)
            Toggle("Automatically verify new revisions", isOn: $profile.automatic)
                .toggleStyle(.switch)
            Text("Checks run in the task worktree, in the order shown. Run all includes every configured check.")
                .foregroundStyle(TramaTheme.muted)
                .fixedSize(horizontal: false, vertical: true)
            VStack(alignment: .leading, spacing: 8) {
                Picker("Independent reviewer", selection: Binding(
                    get: { profile.reviewAgent ?? "" },
                    set: { profile.reviewAgent = $0.isEmpty ? nil : $0 }
                )) {
                    Text("Off").tag("")
                    Text("Codex").tag("codex")
                    Text("Claude Code").tag("claude")
                }
                Stepper(value: Binding(get: { profile.fixAttempts ?? 0 }, set: { profile.fixAttempts = $0 }), in: 0...3) {
                    let attempts = profile.fixAttempts ?? 0
                    Text(attempts == 0 ? "Automatic repairs off" : "Automatic repairs: up to \(attempts) per task")
                }
                Text("After automatic checks pass, the reviewer inspects an isolated copy of the exact proposal. Failed checks or actionable findings can trigger a repair and another verification. Approve the final proposal in Review.")
                    .foregroundStyle(TramaTheme.muted)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .disabled(!profile.automatic)
            TramaDivider()
            HStack {
                Text("Checks").font(TramaTheme.emphasis)
                Spacer()
                Button("Add check", systemImage: "plus") { profile.checks.append(ProfileCheck()) }
                    .buttonStyle(TramaButtonStyle.secondary)
                    .disabled(profile.checks.count >= 32)
            }
            if profile.checks.isEmpty {
                ContentUnavailableView("No checks configured", systemImage: "checklist")
                    .frame(minHeight: 140)
            } else {
                ScrollView {
                    VStack(spacing: 10) {
                        ForEach($profile.checks) { $check in
                            VStack(alignment: .leading, spacing: 8) {
                                HStack(spacing: 8) {
                                    TextField("Check name", text: $check.name)
                                        .textFieldStyle(.roundedBorder)
                                    Toggle("Auto", isOn: $check.automatic)
                                        .help("Include this check in automatic verification")
                                    Button { move(check.id, by: -1) } label: { Image(systemName: "arrow.up") }
                                        .disabled(profile.checks.first?.id == check.id)
                                        .help("Move up").accessibilityLabel("Move check up")
                                    Button { move(check.id, by: 1) } label: { Image(systemName: "arrow.down") }
                                        .disabled(profile.checks.last?.id == check.id)
                                        .help("Move down").accessibilityLabel("Move check down")
                                    Button(role: .destructive) {
                                        let id = check.id
                                        profile.checks.removeAll { $0.id == id }
                                    } label: { Image(systemName: "trash") }
                                    .help("Remove check").accessibilityLabel("Remove check")
                                }
                                TextField("Command, e.g. go test ./...", text: $check.command, axis: .vertical)
                                    .textFieldStyle(.roundedBorder)
                                    .font(TramaTheme.font)
                                    .lineLimit(1...4)
                            }
                            .buttonStyle(.borderless)
                            .projectCard()
                        }
                    }
                }
                .frame(minHeight: 150, idealHeight: 325, maxHeight: 390)
            }
            if let error {
                Label(error, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(TramaTheme.failure)
            }
            HStack {
                Spacer()
                Button("Cancel") { dismiss() }
                    .keyboardShortcut(.cancelAction)
                Button(saving ? "Saving…" : "Save profile") {
                    saving = true
                    error = nil
                    Task {
                        defer { saving = false }
                        do {
                            try await save(profile)
                            dismiss()
                        } catch {
                            self.error = error.localizedDescription
                        }
                    }
                }
                .keyboardShortcut(.defaultAction)
                .disabled(!valid)
            }
        }
        .padding(22)
        .frame(width: 650)
        .background(TramaTheme.canvas)
        .disabled(saving)
        .interactiveDismissDisabled(saving)
    }

    private func move(_ id: String, by offset: Int) {
        guard let index = profile.checks.firstIndex(where: { $0.id == id }),
              profile.checks.indices.contains(index + offset) else { return }
        profile.checks.swapAt(index, index + offset)
    }
}

struct VerificationProfilePanel: View {
    let profile: VerificationProfile?
    let results: [CheckResult]
    let revision: String?
    let canRun: Bool
    let busy: Bool
    let edit: () -> Void
    let run: (String?) -> Void

    private var checks: [ProfileCheck] { profile?.checks ?? [] }

    private var previousChecks: [CheckResult] {
        let visible = Set(checks.compactMap { recordedResult(for: $0)?.id })
        return results.filter { !visible.contains($0.id) && $0.id != independentReview?.id }
    }

    private var independentReview: CheckResult? {
        results.first { $0.checkId == "trama independent review" && $0.result.revision == revision }
    }

    private func recordedResult(for check: ProfileCheck) -> CheckResult? {
        let matching = results.filter { $0.checkId == check.id }
        return matching.first { $0.result.revision == revision } ??
            matching.max { max($0.result.startedAt ?? 0, $0.result.finishedAt) < max($1.result.startedAt ?? 0, $1.result.finishedAt) }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Verification profile").font(TramaTheme.emphasis)
                    if let profile {
                        Text(profile.automatic ? "\(checks.filter(\.automatic).count) automatic checks" : "Automatic verification off")
                            .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                    }
                }
                Spacer()
                Button(checks.isEmpty ? "Configure" : "Edit profile", systemImage: "slider.horizontal.3", action: edit)
                    .buttonStyle(TramaButtonStyle.secondary)
                    .disabled(busy)
                if !checks.isEmpty {
                    Button("Run all", systemImage: "play.fill") { run(nil) }
                        .buttonStyle(TramaButtonStyle.primary)
                        .disabled(!canRun)
                }
            }
            if checks.isEmpty {
                Text("Save the test, lint and build commands for this project.")
                    .foregroundStyle(TramaTheme.muted)
            }
            ForEach(checks) { check in
                CheckResultRow(check: check, recorded: recordedResult(for: check), revision: revision,
                               automatic: profile?.automatic == true && check.automatic, canRun: canRun,
                               run: { run(check.id) })
            }
            if let independentReview {
                CheckResultRow(recorded: independentReview, revision: revision, automatic: true)
            } else if profile?.automatic == true, let agent = profile?.reviewAgent, !agent.isEmpty {
                Label("Independent review · \(agent == "codex" ? "Codex" : "Claude Code")", systemImage: "person.crop.circle.badge.checkmark")
                    .foregroundStyle(TramaTheme.muted)
            }
            if !previousChecks.isEmpty {
                DisclosureGroup("Previous check results") {
                    VStack(alignment: .leading, spacing: 10) {
                        ForEach(previousChecks) { result in
                            CheckResultRow(recorded: result, revision: revision)
                        }
                    }
                }
            }
        }
        .projectCard()
    }
}

struct CheckResultRow: View {
    var check: ProfileCheck?
    let recorded: CheckResult?
    let revision: String?
    var automatic = false
    var canRun = false
    var run: (() -> Void)?

    private var result: Verification? { recorded?.result }
    private var stale: Bool {
        guard let result else { return false }
        return result.revision != revision || (check != nil && check?.command != result.command)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            TramaDivider()
            HStack(spacing: 10) {
                Text(check?.name ?? recorded?.name ?? "Check").font(TramaTheme.emphasis)
                if automatic {
                    Text("Auto").font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                }
                Spacer()
                if let result {
                    Label(stale ? "Previous result" : result.status.label, systemImage: icon(result.status))
                        .foregroundStyle(stale || result.status.isInProgress ? TramaTheme.muted :
                                            result.status == .passed ? TramaTheme.success : TramaTheme.failure)
                    if let duration = result.durationLabel {
                        Text(duration).font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                    }
                } else {
                    Text("Not run").foregroundStyle(TramaTheme.muted)
                }
                if let run {
                    Button(result == nil ? "Run" : "Run again", action: run)
                        .buttonStyle(TramaButtonStyle.secondary)
                        .disabled(!canRun)
                }
            }
            Text(verbatim: check?.command ?? result?.command ?? "")
                .font(TramaTheme.mono).textSelection(.enabled)
            if let result {
                if stale {
                    Text("Recorded for revision \(result.revision.prefix(8)) · \(result.status.label)")
                        .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                    if let check, check.command != result.command {
                        Text(verbatim: result.command).font(TramaTheme.mono).foregroundStyle(TramaTheme.muted)
                    }
                }
                if let note = recorded?.note {
                    Text(note).foregroundStyle(TramaTheme.warning)
                }
                if let code = result.exitCode {
                    Text("Exit code \(code)").font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                }
                if let output = result.output, !output.isEmpty {
                    DisclosureGroup("Log") {
                        Text(verbatim: output)
                            .font(TramaTheme.mono).textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(10)
                            .background(TramaTheme.editor, in: RoundedRectangle(cornerRadius: 6))
                    }
                }
                if result.truncated == true {
                    Text("Log limited to 64 KiB").font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                }
            }
        }
    }

    private func icon(_ status: Verification.Status) -> String {
        switch status {
        case .queued: "clock"
        case .running: "hourglass"
        case .passed: "checkmark.circle"
        case .failed, .timedOut, .interrupted: "exclamationmark.circle"
        }
    }
}
