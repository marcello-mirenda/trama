import SwiftUI

struct GoalView: View {
    @ObservedObject var workspace: Workspace
    @Environment(\.dismiss) private var dismiss
    @State private var prompt = ""
    @State private var confirmDiscard = false
    @State private var confirmFailedTests = false
    @State private var command = ""
    @State private var agentID = "codex"
    @State private var tab: Tab = .summary

    private enum Tab: String, CaseIterable {
        case summary = "Summary"
        case diff = "Diff"
        case tests = "Tests"
        case activity = "Activity"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                Text(workspace.goal?.state == .review ? "Task review" : "Task")
                    .font(.title2.weight(.semibold))
                Spacer()
                if workspace.busy { ProgressView().controlSize(.small) }
                Button("Close") { dismiss() }
                    .keyboardShortcut(.cancelAction)
                    .disabled(workspace.busy)
            }

            if let error = workspace.goalError {
                Label(error, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(.red)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if let goal = workspace.goal {
                switch goal.state {
                case .running: activity(goal)
                case .review: review(goal)
                default: result(goal)
                }
            } else {
                form
            }
        }
        .padding(22)
        .frame(minWidth: 680, idealWidth: 760, minHeight: 440, idealHeight: 530)
        .interactiveDismissDisabled(workspace.busy)
        .task(id: workspace.goal?.id) {
            if workspace.goal == nil { await workspace.loadAgents() }
            if workspace.goal?.state == .review && workspace.proposal == nil { workspace.refreshProposal() }
        }
        .onChange(of: workspace.goal?.state) {
            if workspace.goal?.state == .review && workspace.proposal == nil { workspace.refreshProposal() }
        }
        .onChange(of: workspace.goal?.id, initial: true) {
            tab = .summary
            command = workspace.goal?.verification?.command ?? workspace.tasks.compactMap(\.verification).first?.command ?? ""
        }
        .alert("Discard the proposal?", isPresented: $confirmDiscard) {
            Button("Cancel", role: .cancel) {}
            Button("Discard proposal", role: .destructive) { workspace.discardProposal() }
        } message: {
            Text("Trama will delete the temporary worktree and its proposed changes.")
        }
        .alert("Tests failed", isPresented: $confirmFailedTests) {
            Button("Cancel", role: .cancel) {}
            Button("Accept anyway") { workspace.acceptProposal(confirmFailedTests: true) }
        } message: {
            Text("The last test run for this diff failed.")
        }
    }

    private var form: some View {
        VStack(alignment: .leading, spacing: 10) {
            if workspace.agents.isEmpty && workspace.goalError == nil {
                ProgressView("Finding agents…").controlSize(.small)
            } else if !workspace.agents.isEmpty {
                Picker("Agent", selection: $agentID) {
                    ForEach(workspace.agents) { agent in
                        Text(agent.available ? agent.name : "\(agent.name) (unavailable)").tag(agent.id)
                    }
                }
                .disabled(workspace.busy)
            }
            Text("Describe the objective")
                .font(.headline)
            TextEditor(text: $prompt)
                .font(.body)
                .padding(6)
                .overlay { RoundedRectangle(cornerRadius: 6).strokeBorder(.quaternary) }
                .accessibilityLabel("Task objective")
                .disabled(workspace.busy)
            Text(agentHelp)
                .foregroundStyle(.secondary)
            if workspace.hasChanges {
                Text("Save or discard the current file edits before starting the task.")
                    .foregroundStyle(.secondary)
            }
            if prompt.utf8.count > 4096 {
                Text("The objective must fit in 4,096 bytes.")
                    .foregroundStyle(.secondary)
            }
            HStack {
                Spacer()
                Button("Start task") { workspace.startGoal(prompt: prompt, agent: agentID) }
                    .buttonStyle(.borderedProminent)
                    .disabled(workspace.busy || workspace.hasChanges || selectedAgent?.available != true ||
                              prompt.utf8.count > 4096 || prompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
    }

    private var selectedAgent: AgentOption? { workspace.agents.first { $0.id == agentID } }

    private var agentHelp: String {
        if let message = selectedAgent?.message { return message }
        if agentID == "demo" { return "The demo agent writes the objective to a Markdown file in the temporary worktree." }
        return "Codex uses your CLI session and works in a temporary Git worktree. You can review its changes before accepting them."
    }

    private func activity(_ goal: GoalInfo) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(goal.prompt).font(.headline).lineLimit(4).textSelection(.enabled)
            Label("\(goal.agentName) · \(goal.branch)", systemImage: "arrow.triangle.branch")
                .font(.callout).foregroundStyle(.secondary)
            GoalActivityView(events: goal.activity ?? [], followsLatest: true)
            HStack {
                if workspace.goalError != nil {
                    Button("Refresh activity") { workspace.reloadActivity() }
                }
                Spacer()
                Button(goal.stopRequested == true ? "Stopping…" : "Stop", role: .destructive) {
                    workspace.cancelGoal()
                }
                .disabled(workspace.busy || goal.stopRequested == true)
            }
        }
    }

    private func review(_ goal: GoalInfo) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Picker("Review section", selection: $tab) {
                ForEach(Tab.allCases.filter { $0 != .activity || goal.activity?.isEmpty == false }, id: \.self) {
                    Text($0.rawValue).tag($0)
                }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            Group {
                switch tab {
                case .summary:
                    ScrollView { TaskDetails(task: goal) }
                case .diff:
                    if let proposal = workspace.proposal {
                        if proposal.files.isEmpty {
                            ContentUnavailableView("No changes to merge", systemImage: "doc")
                        } else {
                            DiffFilesView(files: proposal.files)
                        }
                    } else if workspace.busy {
                        ProgressView("Loading diff…")
                    } else {
                        ContentUnavailableView("Diff not loaded", systemImage: "doc.text.magnifyingglass")
                    }
                case .tests:
                    tests(goal)
                case .activity:
                    GoalActivityView(events: goal.activity ?? [])
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)

            HStack {
                Button("Refresh diff", systemImage: "arrow.clockwise") { workspace.refreshProposal() }
                    .disabled(workspace.busy)
                Spacer()
                Button("Discard proposal", role: .destructive) { confirmDiscard = true }
                    .disabled(workspace.busy)
                Button("Accept to branch") {
                    if let verification = goal.verification, verification.revision == workspace.proposal?.revision,
                       verification.status != .passed {
                        confirmFailedTests = true
                    } else {
                        workspace.acceptProposal()
                    }
                }
                    .buttonStyle(.borderedProminent)
                    .disabled(workspace.busy || workspace.proposal?.files.isEmpty != false)
            }
        }
    }

    private func tests(_ goal: GoalInfo) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Command to run in the temporary worktree").font(.callout.weight(.medium))
            HStack {
                TextField("e.g. go test ./...", text: $command)
                    .textFieldStyle(.roundedBorder)
                    .font(.body.monospaced())
                    .disabled(workspace.busy)
                    .accessibilityLabel("Test command")
                Button(workspace.verifying ? "Running tests…" : "Run tests") { workspace.verifyProposal(command: command) }
                    .disabled(workspace.busy || workspace.proposal == nil ||
                              command.utf8.count > 4096 || command.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
            ScrollView {
                VerificationDetails(verification: goal.verification, revision: workspace.proposal?.revision)
                    .projectCard()
            }
        }
    }

    private func result(_ goal: GoalInfo) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            if goal.state == .queued, let branch = goal.proposalBranch {
                Label("Branch ready to merge", systemImage: "arrow.triangle.branch").font(.headline)
                Text("\(branch) → \(goal.branch)")
                    .font(.caption.monospaced()).textSelection(.enabled)
                if let commit = goal.commit { Text(commit).font(.caption.monospaced()).textSelection(.enabled) }
                Button("Show branch in repository") { dismiss() }.buttonStyle(.borderedProminent)
            } else if let commit = goal.mergeCommit ?? goal.commit {
                Label("Proposal merged into \(goal.branch)", systemImage: "checkmark.circle")
                    .font(.headline)
                Text(commit)
                    .font(.caption.monospaced())
                    .textSelection(.enabled)
            } else {
                Label("Proposal discarded", systemImage: "trash")
                    .font(.headline)
            }
            if let warning = goal.warning {
                Label(warning, systemImage: "exclamationmark.triangle")
            }
            Spacer()
            Button("New task") {
                prompt = ""
                workspace.newGoal()
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
