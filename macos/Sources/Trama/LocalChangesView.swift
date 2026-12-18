import SwiftUI

struct LocalChangesView: View {
    @ObservedObject var workspace: Workspace
    @Environment(\.dismiss) private var dismiss
    @State private var tab: Tab = .changes
    @State private var selection: GitLocalFile?
    @State private var commitMessage = ""

    private enum Tab: Hashable { case changes, stashes }

    private var canEdit: Bool {
        !workspace.busy && !workspace.hasChanges && workspace.localChanges?.inProgress == false
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text("Local Changes").font(TramaTheme.emphasis)
                    if let branch = workspace.project?.branch {
                        Text(branch == "(detached)" ? "Detached HEAD" : branch)
                            .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                    }
                }
                Spacer()
                if workspace.busy { ProgressView().controlSize(.small) }
                Button("Refresh", systemImage: "arrow.clockwise") { workspace.refreshLocalChanges() }
                    .buttonStyle(TramaButtonStyle.secondary)
                    .disabled(workspace.busy)
                Button("Close") { dismiss() }
                    .buttonStyle(TramaButtonStyle.secondary)
                    .keyboardShortcut(.cancelAction)
                    .disabled(workspace.busy)
            }
            if let error = workspace.localChangesError {
                Label(error, systemImage: "exclamationmark.triangle").foregroundStyle(TramaTheme.failure)
                    .textSelection(.enabled)
            } else if let message = workspace.localChangesMessage {
                Label(message, systemImage: "checkmark.circle").foregroundStyle(TramaTheme.success)
            }
            if workspace.hasChanges {
                Text("Save your open file before changing the worktree.")
                    .foregroundStyle(TramaTheme.warning)
            }
            if let changes = workspace.localChanges {
                if changes.inProgress {
                    Text("Finish the Git operation in progress before committing or stashing.")
                        .foregroundStyle(TramaTheme.warning)
                }
                if changes.hiddenPaths {
                    Text("Some Git paths cannot be displayed individually.").foregroundStyle(TramaTheme.warning)
                }
                Picker("Local Git activity", selection: $tab) {
                    Text("Changes").tag(Tab.changes)
                    Text("Stashes (\(changes.stashes.count))").tag(Tab.stashes)
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                if tab == .changes { changesPanel(changes) }
                else { stashesPanel(changes) }
            } else if workspace.busy {
                ProgressView("Reading Git status…").frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                ContentUnavailableView("Local changes unavailable", systemImage: "exclamationmark.triangle")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .font(TramaTheme.font)
        .padding(22)
        .frame(minWidth: 700, idealWidth: 820, minHeight: 450, idealHeight: 560)
        .background(TramaTheme.canvas)
        .interactiveDismissDisabled(workspace.busy)
        .task { workspace.refreshLocalChanges() }
        .onChange(of: workspace.localChanges?.files, initial: true) {
            let files = workspace.localChanges?.files ?? []
            if let selection, files.contains(selection) { return }
            selection = files.first
        }
    }

    private func changesPanel(_ changes: GitLocalChanges) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            if changes.files.isEmpty {
                ContentUnavailableView(
                    changes.dirty ? "Changes without a preview" : "Clean worktree",
                    systemImage: changes.dirty ? "doc" : "checkmark.circle"
                )
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                HSplitView {
                    List(selection: $selection) {
                        ForEach(GitChangeArea.allCases, id: \.self) { area in
                            let files = changes.files.filter { $0.area == area }
                            if !files.isEmpty {
                                Section(area.title) {
                                    ForEach(files) { file in
                                        HStack(spacing: 8) {
                                            Text(file.status).font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                                            Text(file.path).lineLimit(1).truncationMode(.middle).help(file.path)
                                        }
                                        .tag(file)
                                    }
                                }
                            }
                        }
                    }
                    .listStyle(.sidebar)
                    .accessibilityLabel("Changed files")
                    .frame(minWidth: 180, idealWidth: 220, maxWidth: 290)
                    VStack(spacing: 0) {
                        if let selection {
                            HStack {
                                Text(selection.area.title).foregroundStyle(TramaTheme.muted)
                                Spacer()
                                Button(selection.area == .staged ? "Unstage file" : "Stage file") {
                                    let action: GitLocalAction = selection.area == .staged
                                        ? .unstage(selection.path) : .stage(selection.path)
                                    workspace.updateLocalChanges(action)
                                }
                                .buttonStyle(TramaButtonStyle.secondary)
                                .disabled(!canEdit)
                            }
                            .padding(8)
                            TramaDivider()
                            LocalDiffPreview(workspace: workspace, file: selection)
                                .id(workspace.localChangesRevision)
                        }
                    }
                    .frame(minWidth: 300, maxWidth: .infinity, maxHeight: .infinity)
                }
                .background(TramaTheme.panel, in: RoundedRectangle(cornerRadius: 8))
                .overlay { RoundedRectangle(cornerRadius: 8).strokeBorder(TramaTheme.border).allowsHitTesting(false) }
            }
            HStack(spacing: 8) {
                Button("Stage all") { workspace.updateLocalChanges(.stageAll) }
                    .disabled(!canEdit || (!changes.hiddenPaths && !changes.files.contains { $0.area != .staged }))
                Button("Stash changes", systemImage: "archivebox") { workspace.updateLocalChanges(.stash) }
                    .help("Save staged, unstaged, and untracked changes in a Git stash.")
                    .disabled(!canEdit || !changes.dirty || !changes.hasHead)
                Spacer(minLength: 4)
                TextField("Commit message", text: $commitMessage)
                    .frame(minWidth: 165, maxWidth: 280)
                    .disabled(!canEdit)
                Button(changes.hasStaged || changes.hasHead ? "Commit staged" : "Create first commit") {
                    workspace.updateLocalChanges(.commit(commitMessage)) { commitMessage = "" }
                }
                .buttonStyle(TramaButtonStyle.primary)
                .disabled(!canEdit || (!changes.hasStaged && (changes.hasHead || changes.dirty)) ||
                          commitMessage.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ||
                          commitMessage.utf8.count > 4096)
            }
            .buttonStyle(TramaButtonStyle.secondary)
            if !changes.hasHead {
                Text("Create the first commit before starting a task or using Git stash.")
                    .foregroundStyle(TramaTheme.muted)
            }
            if commitMessage.utf8.count > 4096 {
                Text("The commit message must fit in 4,096 bytes.").foregroundStyle(TramaTheme.warning)
            }
        }
    }

    private func stashesPanel(_ changes: GitLocalChanges) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            if changes.stashes.isEmpty {
                ContentUnavailableView("No saved stashes", systemImage: "archivebox")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                if changes.dirty {
                    Label("Commit or stash the current changes before applying a saved stash.", systemImage: "info.circle")
                        .foregroundStyle(TramaTheme.muted)
                }
                List(changes.stashes) { stash in
                    HStack {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(stash.subject).lineLimit(2)
                            Text(stash.ref).font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                        }
                        Spacer()
                        Button("Apply", systemImage: "arrow.uturn.backward") {
                            workspace.updateLocalChanges(.applyStash(stash.commit))
                        }
                        .help("Restore the files and their staged state. Keep the saved stash.")
                        .buttonStyle(TramaButtonStyle.secondary)
                        .disabled(!canEdit || changes.dirty || !changes.hasHead)
                    }
                    .padding(.vertical, 4)
                }
                .listStyle(.plain)
            }
        }
    }
}

private struct LocalDiffPreview: View {
    let workspace: Workspace
    let file: GitLocalFile
    @State private var diff: ChangedFile?
    @State private var error: String?

    var body: some View {
        Group {
            if let diff {
                if diff.patch.isEmpty {
                    ContentUnavailableView("No text diff", systemImage: "doc", description: Text(file.path))
                } else {
                    DiffFilesView(files: [diff], layout: .inline)
                }
            } else if let error {
                ContentUnavailableView("Diff unavailable", systemImage: "exclamationmark.triangle", description: Text(error))
            } else {
                ProgressView("Loading diff…").controlSize(.small)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(TramaTheme.editor)
        .task(id: file) {
            diff = nil
            error = nil
            do {
                let result = try await workspace.localDiff(file)
                if !Task.isCancelled { diff = result }
            } catch {
                if !Task.isCancelled { self.error = error.localizedDescription }
            }
        }
    }
}
