import SwiftUI

struct TaskHistoryView: View {
    @ObservedObject var workspace: Workspace
    @Binding var selection: String?
    let newGoal: () -> Void
    let openGoal: (String) -> Void

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Text("Project tasks").font(TramaTheme.emphasis)
                let running = workspace.tasks.filter { $0.state == .running }.count
                if running > 0 {
                    Text("\(running) running").font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                }
                Spacer()
                Button("New task", systemImage: "plus", action: newGoal)
                    .buttonStyle(TramaButtonStyle.primary)
                    .disabled(workspace.busy)
            }
            .padding(18)
            TramaDivider()

            if workspace.tasks.isEmpty {
                ContentUnavailableView("No tasks", systemImage: "list.bullet.rectangle")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                HSplitView {
                    List(workspace.tasks, selection: $selection) { task in
                        TaskRow(task: task).tag(task.id)
                    }
                    .listStyle(.inset)
                    .scrollContentBackground(.hidden)
                    .frame(minWidth: 165, idealWidth: 235, maxWidth: 310, maxHeight: .infinity)
                    .background(TramaTheme.sidebar)

                    if let task = workspace.tasks.first(where: { $0.id == selection }) {
                        TaskDetailPane(workspace: workspace, task: task, openGoal: { openGoal(task.id) }).id(task.id)
                            .frame(minWidth: 280, maxWidth: .infinity)
                    } else {
                        ContentUnavailableView("Select a task", systemImage: "list.bullet.rectangle")
                            .frame(minWidth: 280, maxWidth: .infinity)
                    }
                }
            }
        }
        .background(TramaTheme.canvas)
        .onChange(of: workspace.tasks.map(\.id), initial: true) {
            if !workspace.tasks.contains(where: { $0.id == selection }) { selection = workspace.tasks.first?.id }
        }
    }
}

struct TaskRow: View {
    let task: GoalInfo

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(task.prompt).font(TramaTheme.emphasis).lineLimit(2)
            Text(task.date, format: .dateTime.day().month(.abbreviated).hour().minute())
                .font(TramaTheme.font)
                .foregroundStyle(TramaTheme.muted)
            HStack(spacing: 8) {
                Label(task.statusLabel, systemImage: task.statusIcon)
                    .foregroundStyle(task.state == .running ? TramaTheme.accent : task.outcome == "failed" ? TramaTheme.failure : TramaTheme.muted)
                if let verification = task.verification {
                    Label(task.revision == verification.revision ? verification.status.label : "Tests for a previous diff", systemImage: "testtube.2")
                }
                if let results = task.checkResults, !results.isEmpty, !task.checksRunning {
                    let current = results.filter { $0.result.revision == task.revision }
                    let failed = current.filter { $0.result.status != .passed }.count
                    Label(current.isEmpty ? "Previous checks" : failed > 0 ? "\(failed) failed" : "\(current.count) passed",
                          systemImage: "checklist")
                }
            }
            .font(TramaTheme.font)
            .foregroundStyle(TramaTheme.muted)
            .lineLimit(1)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.vertical, 4)
        .contentShape(Rectangle())
    }
}

private struct TaskDetailPane: View {
    @ObservedObject var workspace: Workspace
    let task: GoalInfo
    let openGoal: () -> Void
    @State private var loaded: GoalInfo?
    @State private var error: String?

    private var current: GoalInfo {
        if let goal = workspace.goal, goal.id == task.id { return goal }
        if let loaded, loaded.updatedAt == task.updatedAt, loaded.state == task.state { return loaded }
        return task
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                if task.state.isOpen {
                    HStack {
                        Button(task.state == .running ? "View activity" : "Open review", systemImage: task.statusIcon, action: openGoal)
                            .buttonStyle(TramaButtonStyle.primary)
                            .disabled(workspace.busy)
                        if task.state == .running {
                            Button(task.stopRequested == true ? "Stopping…" : "Stop", systemImage: "stop.circle", role: .destructive) {
                                workspace.cancelGoal(task.id)
                            }
                            .disabled(workspace.busy || task.stopRequested == true)
                        } else {
                            Button(task.outcome == "interrupted" ? "Resume" : "Restart", systemImage: "arrow.clockwise") { workspace.restartGoal(task.id) }
                                .buttonStyle(TramaButtonStyle.secondary)
                                .disabled(workspace.busy || task.checksRunning)
                        }
                    }
                }
                if current.state == .review || current.state == .queued {
                    let overlapping = workspace.overlappingFiles(for: current)
                    if !overlapping.isEmpty {
                        VStack(alignment: .leading, spacing: 6) {
                            Label("Files changed in other proposals", systemImage: "exclamationmark.triangle")
                                .foregroundStyle(TramaTheme.warning)
                            Text(overlapping.joined(separator: "\n")).font(TramaTheme.font).textSelection(.enabled)
                        }
                        .projectCard()
                    }
                }
                TaskDetails(task: current)
                if current.activity?.isEmpty == false {
                    VStack(alignment: .leading, spacing: 10) {
                        Text("Activity").font(TramaTheme.emphasis)
                        GoalActivityRows(events: current.activity ?? [])
                    }
                    .projectCard()
                }
                if let error {
                    Label(error, systemImage: "exclamationmark.triangle").foregroundStyle(TramaTheme.warning)
                }
            }
            .padding(20)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .task(id: task.updatedAt) {
            guard task.state != .running else { return }
            error = nil
            do {
                let result = try await workspace.fetchTask(projectID: task.projectId, taskID: task.id)
                if !Task.isCancelled { loaded = result }
            } catch {
                if !Task.isCancelled { self.error = error.localizedDescription }
            }
        }
    }
}

struct TaskDetails: View {
    let task: GoalInfo
    var showsTests = true

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            HStack(spacing: 12) {
                Label(task.statusLabel, systemImage: task.statusIcon)
                Text(task.date, format: .dateTime.day().month(.abbreviated).year().hour().minute())
                Label(task.branch, systemImage: "arrow.triangle.branch")
                Text(task.agentName)
            }
            .font(TramaTheme.font)
            .foregroundStyle(TramaTheme.muted)

            if let path = task.worktreePath {
                VStack(alignment: .leading, spacing: 5) {
                    Label("Worktree · \(task.baseCommit.prefix(8))", systemImage: "folder")
                        .foregroundStyle(TramaTheme.muted)
                    Text(path).textSelection(.enabled)
                }
                .font(TramaTheme.font)
            }

            if let execution = task.execution {
                VStack(alignment: .leading, spacing: 5) {
                    Text("Execution settings").font(TramaTheme.emphasis)
                    Text("Primary · \(execution.primary.summary(defaultModel: "Provider default"))")
                    Text("Subagents · \(execution.subagents.summary(defaultModel: "Inherit"))")
                    if task.agentId == "codex", task.skillId == "review-go-changes" {
                        Text("Correctness reviewer · \(execution.reviewGo.correctness.summary(defaultModel: "Inherit"))")
                        Text("Test coverage reviewer · \(execution.reviewGo.testCoverage.summary(defaultModel: "Inherit"))")
                    }
                }
                .font(TramaTheme.font)
                .foregroundStyle(TramaTheme.muted)
                .textSelection(.enabled)
            }

            VStack(alignment: .leading, spacing: 8) {
                Text("Objective").font(TramaTheme.emphasis)
                Text(task.prompt).textSelection(.enabled).fixedSize(horizontal: false, vertical: true)
                if let clarifications = task.clarifications, !clarifications.isEmpty {
                    DisclosureGroup("Brainstorm answers") {
                        VStack(alignment: .leading, spacing: 10) {
                            ForEach(clarifications.indices, id: \.self) { index in
                                let item = clarifications[index]
                                VStack(alignment: .leading, spacing: 3) {
                                    Text(verbatim: item.question).font(TramaTheme.emphasis)
                                    Text(verbatim: item.answer)
                                }
                                .textSelection(.enabled)
                            }
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.top, 8)
                    }
                }
                if let rounds = task.feedback, !rounds.isEmpty {
                    DisclosureGroup("Review history") {
                        ForEach(rounds.indices, id: \.self) { index in
                            VStack(alignment: .leading, spacing: 4) {
                                Text(rounds[index].summary).foregroundStyle(TramaTheme.muted)
                                Text(rounds[index].feedback).font(TramaTheme.emphasis)
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .textSelection(.enabled)
                        }
                    }
                }
                if let skill = task.skillName {
                    Label(skill, systemImage: "sparkles").foregroundStyle(TramaTheme.muted)
                }
            }
            .projectCard()

            if task.state == .interrupted, let snapshot = task.savedDiff {
                DisclosureGroup("Last saved diff · \(snapshot.revision.prefix(8))") {
                    DiffFilesView(files: snapshot.files, layout: .inline)
                        .frame(minHeight: 230, idealHeight: 300)
                }
                .projectCard()
            }

            if !task.state.isOpen, let comments = task.reviewComments, !comments.isEmpty {
                DisclosureGroup("Review comments") {
                    VStack(alignment: .leading, spacing: 12) {
                        ForEach(comments) { comment in
                            VStack(alignment: .leading, spacing: 5) {
                                Text(comment.reference).font(TramaTheme.emphasis)
                                Text("\(comment.status.rawValue.capitalized) · \(comment.revision.prefix(8))")
                                    .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                                Text(comment.text)
                            }
                            .textSelection(.enabled)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .projectCard()
            }

            VStack(alignment: .leading, spacing: 8) {
                Text("Result").font(TramaTheme.emphasis)
                Text(task.summary)
                    .foregroundStyle(task.outcome == "failed" ? TramaTheme.failure : TramaTheme.text)
                    .textSelection(.enabled)
                if let commit = task.commit {
                    Label(commit, systemImage: task.state.icon)
                        .font(TramaTheme.font).textSelection(.enabled)
                }
                if let branch = task.proposalBranch {
                    Text("\(branch) → \(task.branch)").font(TramaTheme.font).textSelection(.enabled)
                }
                if let merge = task.mergeCommit, merge != task.commit, task.state == .accepted {
                    Label(merge, systemImage: "arrow.triangle.merge")
                        .font(TramaTheme.font).textSelection(.enabled)
                }
                if let warning = task.warning {
                    Label(warning, systemImage: "exclamationmark.triangle").foregroundStyle(TramaTheme.warning)
                }
                if let files = task.files, !files.isEmpty {
                    TramaDivider()
                    ForEach(files) { file in
                        HStack(alignment: .firstTextBaseline) {
                            Text(file.path).font(TramaTheme.font)
                            Spacer(minLength: 10)
                            Text(file.statusLabel).font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                        }
                    }
                }
            }
            .projectCard()

            if let commands = task.localCommands, !commands.isEmpty {
                LocalCommandDetails(commands: commands).projectCard()
            }

            if showsTests {
                if let checks = task.checkResults, !checks.isEmpty {
                    VStack(alignment: .leading, spacing: 10) {
                        Text("Verification checks").font(TramaTheme.emphasis)
                        ForEach(checks) { check in
                            CheckResultRow(recorded: check, revision: task.revision)
                        }
                    }
                    .projectCard()
                }
                if task.verification != nil || task.checkResults?.isEmpty != false {
                    VerificationDetails(verification: task.verification, revision: task.revision)
                        .projectCard()
                }
            }
        }
    }
}

struct VerificationDetails: View {
    let verification: Verification?
    let revision: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            Text("Tests").font(TramaTheme.emphasis)
            if let verification {
                HStack {
                    Label(verification.status.label, systemImage: verification.status == .passed ? "checkmark.circle" : "exclamationmark.circle")
                        .foregroundStyle(verification.status == .passed ? TramaTheme.success : TramaTheme.failure)
                    if let code = verification.exitCode { Text("Exit code \(code)") }
                    if let duration = verification.durationLabel { Text(duration) }
                    Spacer(minLength: 8)
                    Text(verification.date, format: .dateTime.day().month(.abbreviated).hour().minute())
                }
                .font(TramaTheme.font)
                if revision != verification.revision {
                    Label("This result is for a previous diff.", systemImage: "arrow.clockwise")
                        .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                }
                Text(verification.command).font(TramaTheme.font).textSelection(.enabled)
                if let output = verification.output, !output.isEmpty {
                    Text(verbatim: output)
                        .font(TramaTheme.font)
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(10)
                        .background(TramaTheme.editor, in: RoundedRectangle(cornerRadius: 6))
                }
                if verification.truncated == true {
                    Text("Log limited to 64 KiB").font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                }
            } else {
                Text("Not run").foregroundStyle(TramaTheme.muted)
            }
        }
    }
}
