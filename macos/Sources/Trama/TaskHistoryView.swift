import SwiftUI

struct TaskHistoryView: View {
    @ObservedObject var workspace: Workspace
    @Binding var selection: String?
    let openGoal: () -> Void

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Text("Task del progetto").font(.title2.weight(.semibold))
                Spacer()
                Button(workspace.goal?.state.isOpen == true ? "Apri task" : "Nuovo task", action: openGoal)
                    .buttonStyle(.borderedProminent)
                    .disabled(workspace.busy)
            }
            .padding(18)
            Divider()

            if workspace.tasks.isEmpty {
                ContentUnavailableView("Nessun task", systemImage: "list.bullet.rectangle")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                HSplitView {
                    List(workspace.tasks, selection: $selection) { task in
                        TaskRow(task: task).tag(task.id)
                    }
                    .listStyle(.inset)
                    .frame(minWidth: 165, idealWidth: 235, maxWidth: 310)

                    if let task = workspace.tasks.first(where: { $0.id == selection }) {
                        TaskDetailPane(workspace: workspace, task: task, openGoal: openGoal).id(task.id)
                            .frame(minWidth: 280, maxWidth: .infinity)
                    } else {
                        ContentUnavailableView("Seleziona un task", systemImage: "list.bullet.rectangle")
                            .frame(minWidth: 280, maxWidth: .infinity)
                    }
                }
            }
        }
        .onChange(of: workspace.tasks.map(\.id), initial: true) {
            if !workspace.tasks.contains(where: { $0.id == selection }) { selection = workspace.tasks.first?.id }
        }
    }
}

struct TaskRow: View {
    let task: GoalInfo

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(task.prompt).font(.callout.weight(.medium)).lineLimit(2)
            Text(task.date, format: .dateTime.day().month(.abbreviated).hour().minute())
                .font(.caption)
                .foregroundStyle(.secondary)
            HStack(spacing: 8) {
                Label(task.state.label, systemImage: task.state.icon)
                if let verification = task.verification {
                    Label(task.revision == verification.revision ? verification.status.label : "Test su diff precedente", systemImage: "testtube.2")
                }
            }
            .font(.caption2)
            .foregroundStyle(.secondary)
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
                    Button(task.state == .running ? "Segui attività" : "Apri revisione", systemImage: task.state.icon, action: openGoal)
                        .disabled(workspace.busy)
                }
                TaskDetails(task: current)
                if current.activity?.isEmpty == false {
                    VStack(alignment: .leading, spacing: 10) {
                        Text("Attività").font(.headline)
                        GoalActivityRows(events: current.activity ?? [])
                    }
                    .projectCard()
                }
                if let error {
                    Label(error, systemImage: "exclamationmark.triangle").foregroundStyle(.secondary)
                }
            }
            .padding(20)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .task(id: task.updatedAt) {
            guard !task.state.isOpen else { return }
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
                Label(task.state.label, systemImage: task.state.icon)
                Text(task.date, format: .dateTime.day().month(.abbreviated).year().hour().minute())
                Label(task.branch, systemImage: "arrow.triangle.branch")
                Text(task.agentName)
            }
            .font(.caption)
            .foregroundStyle(.secondary)

            VStack(alignment: .leading, spacing: 8) {
                Text("Obiettivo").font(.headline)
                Text(task.prompt).textSelection(.enabled).fixedSize(horizontal: false, vertical: true)
            }
            .projectCard()

            VStack(alignment: .leading, spacing: 8) {
                Text("Risultato").font(.headline)
                Text(task.summary)
                    .foregroundStyle(task.outcome == "failed" ? Color.red : Color.primary)
                    .textSelection(.enabled)
                if let commit = task.commit {
                    Label(commit, systemImage: task.state.icon)
                        .font(.caption.monospaced()).textSelection(.enabled)
                }
                if let branch = task.proposalBranch {
                    Text("\(branch) → \(task.branch)").font(.caption.monospaced()).textSelection(.enabled)
                }
                if let merge = task.mergeCommit, merge != task.commit, task.state == .accepted {
                    Label(merge, systemImage: "arrow.triangle.merge")
                        .font(.caption.monospaced()).textSelection(.enabled)
                }
                if let warning = task.warning {
                    Label(warning, systemImage: "exclamationmark.triangle").foregroundStyle(.secondary)
                }
                if let files = task.files, !files.isEmpty {
                    Divider()
                    ForEach(files) { file in
                        HStack(alignment: .firstTextBaseline) {
                            Text(file.path).font(.callout.monospaced())
                            Spacer(minLength: 10)
                            Text(file.statusLabel).font(.caption).foregroundStyle(.secondary)
                        }
                    }
                }
            }
            .projectCard()

            if showsTests {
                VerificationDetails(verification: task.verification, revision: task.revision)
                    .projectCard()
            }
        }
    }
}

struct VerificationDetails: View {
    let verification: Verification?
    let revision: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            Text("Test").font(.headline)
            if let verification {
                HStack {
                    Label(verification.status.label, systemImage: verification.status == .passed ? "checkmark.circle" : "exclamationmark.circle")
                        .foregroundStyle(verification.status == .passed ? Color.green : Color.red)
                    if let code = verification.exitCode { Text("Exit code \(code)") }
                    Spacer(minLength: 8)
                    Text(verification.date, format: .dateTime.day().month(.abbreviated).hour().minute())
                }
                .font(.caption)
                if let revision, revision != verification.revision {
                    Label("Risultato riferito a un diff precedente", systemImage: "arrow.clockwise")
                        .font(.callout).foregroundStyle(.secondary)
                }
                Text(verification.command).font(.callout.monospaced()).textSelection(.enabled)
                if let output = verification.output, !output.isEmpty {
                    Text(verbatim: output)
                        .font(.caption.monospaced())
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(10)
                        .background(.quaternary.opacity(0.35), in: RoundedRectangle(cornerRadius: 6))
                }
                if verification.truncated == true {
                    Text("Log mostrato fino a 64 KiB").font(.caption).foregroundStyle(.secondary)
                }
            } else {
                Text("Non eseguiti").foregroundStyle(.secondary)
            }
        }
    }
}
