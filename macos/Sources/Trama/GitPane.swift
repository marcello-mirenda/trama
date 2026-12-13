import AppKit
import SwiftUI

enum GitPaneTab: Hashable {
    case commits, branches
}

struct GitPane: View {
    @ObservedObject var workspace: Workspace
    @Binding var tab: GitPaneTab
    @State private var expanded = true
    @State private var diffSelection: GitDiffSelection?
    @State private var mergeBranch: GitProposalBranch?

    private var branches: [GitProposalBranch] {
        workspace.project?.proposals?.filter { $0.status != .merged } ?? []
    }

    var body: some View {
        DisclosureGroup(isExpanded: $expanded) {
            VStack(alignment: .leading, spacing: 6) {
                Picker("Attività Git", selection: $tab) {
                    Text("Commit").tag(GitPaneTab.commits)
                    Text("Branch (\(branches.count))").tag(GitPaneTab.branches)
                }
                .pickerStyle(.segmented)
                .labelsHidden()
                .frame(maxWidth: 250)

                if let message = workspace.gitMessage {
                    Label(message, systemImage: "checkmark.circle").font(.caption).foregroundStyle(.secondary)
                }
                if tab == .commits { commitList }
                else { branchList }
            }
            .padding(.top, 8)
        } label: {
            Label("Git", systemImage: "arrow.triangle.branch").font(.callout.weight(.semibold))
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 9)
        .background(Color(nsColor: .controlBackgroundColor))
        .onChange(of: tab) { expanded = true }
        .sheet(item: $diffSelection) { selection in
            if let project = workspace.project {
                GitDiffSheet(workspace: workspace, projectID: project.id, selection: selection)
            }
        }
        .alert("Integrare la proposta?", isPresented: showMerge, presenting: mergeBranch) { branch in
            Button("Annulla", role: .cancel) {}
            Button("Esegui merge") { workspace.mergeBranch(branch) }
        } message: { branch in
            Text("Trama integrerà il commit revisionato di \(branch.branch) in \(branch.target).")
        }
    }

    private var showMerge: Binding<Bool> {
        Binding(get: { mergeBranch != nil }, set: { if !$0 { mergeBranch = nil } })
    }

    @ViewBuilder private var commitList: some View {
        if let commits = workspace.project?.commits {
            if commits.isEmpty {
                empty("Nessun commit sul ramo aperto")
            } else {
                List(commits, id: \.hash) { commit in
                    HStack {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(verbatim: commit.subject).lineLimit(1).help(commit.subject)
                            HStack {
                                Text(String(commit.hash.prefix(8))).monospaced().help(commit.hash)
                                Text(verbatim: commit.author).lineLimit(1)
                                if let date = try? Date(commit.date, strategy: .iso8601) {
                                    Text(date, format: .dateTime.day().month().hour().minute())
                                }
                            }
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        }
                        .textSelection(.enabled)
                        Spacer(minLength: 4)
                        Button("Apri diff", systemImage: "doc.text.magnifyingglass") { diffSelection = .commit(commit) }
                            .labelStyle(.iconOnly)
                            .help("Apri diff del commit")
                        Button("Copia hash", systemImage: "doc.on.doc") { copy(commit.hash) }
                            .labelStyle(.iconOnly)
                            .help("Copia hash del commit")
                    }
                    .buttonStyle(.borderless)
                    .padding(.vertical, 2)
                }
                .listStyle(.plain)
                .frame(height: min(157, CGFloat(commits.count) * 44 + 8))
            }
        } else {
            empty("Cronologia non disponibile")
        }
    }

    @ViewBuilder private var branchList: some View {
        if workspace.project?.proposals == nil {
            empty("Branch delle proposte non disponibili")
        } else if branches.isEmpty {
            empty("Nessun branch da integrare")
        } else {
            if workspace.hasChanges {
                Text("Salva o scarta il testo aperto prima del merge.")
                    .font(.caption).foregroundStyle(.secondary)
            } else if workspace.project?.dirty == true {
                Text("Porta il ramo di destinazione a uno stato pulito prima del merge.")
                    .font(.caption).foregroundStyle(.secondary)
            }
            List(branches) { branch in
                HStack(spacing: 8) {
                    VStack(alignment: .leading, spacing: 3) {
                        Text(workspace.tasks.first { $0.id == branch.id }?.prompt ?? branch.branch)
                            .font(.callout.weight(.medium)).lineLimit(1)
                        Text("\(branch.branch) → \(branch.target)")
                            .font(.caption.monospaced()).lineLimit(1).truncationMode(.middle)
                            .help("\(branch.branch) → \(branch.target)")
                        Text(branch.status.label).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                    }
                    Spacer(minLength: 0)
                    Button("Diff", systemImage: "doc.text.magnifyingglass") { diffSelection = .branch(branch) }
                        .labelStyle(.iconOnly).help("Apri diff revisionato")
                        .buttonStyle(.borderless)
                    if branch.status == .missing {
                        Button("Ripristina", action: { workspace.restoreBranch(branch) })
                            .disabled(workspace.busy)
                    } else {
                        Button("Merge") { mergeBranch = branch }
                            .disabled(branch.status != .ready || workspace.busy || workspace.hasChanges || workspace.project?.dirty != false)
                    }
                    Menu {
                        Button("Copia nome del branch") { copy(branch.branch) }
                        Button("Copia hash del commit") { copy(branch.commit) }
                    } label: {
                        Label("Azioni branch", systemImage: "ellipsis.circle").labelStyle(.iconOnly)
                    }
                    .menuStyle(.borderlessButton)
                    .fixedSize()
                }
                .font(.callout)
                .padding(.vertical, 3)
            }
            .listStyle(.plain)
            .frame(height: min(157, CGFloat(branches.count) * 60 + 8))
        }
    }

    private func empty(_ message: String) -> some View {
        Text(message).font(.callout).foregroundStyle(.secondary).padding(.vertical, 8)
    }

    private func copy(_ text: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
    }
}

private enum GitDiffSelection: Identifiable {
    case branch(GitProposalBranch), commit(GitCommit)

    var id: String {
        switch self {
        case let .branch(branch): "branch:\(branch.id)"
        case let .commit(commit): "commit:\(commit.hash)"
        }
    }

    var title: String {
        switch self {
        case .branch: "Diff revisionato"
        case .commit: "Diff del commit"
        }
    }

    var detail: String {
        switch self {
        case let .branch(branch): "\(branch.branch) → \(branch.target)"
        case let .commit(commit): "\(commit.hash.prefix(8)) · \(commit.subject)"
        }
    }
}

private struct GitDiffSheet: View {
    @ObservedObject var workspace: Workspace
    @Environment(\.dismiss) private var dismiss
    let projectID: String
    let selection: GitDiffSelection
    @State private var proposal: Proposal?
    @State private var error: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text(selection.title).font(.title2.weight(.semibold))
                    Text(selection.detail).font(.caption.monospaced()).textSelection(.enabled)
                }
                Spacer()
                Button("Chiudi") { dismiss() }.keyboardShortcut(.cancelAction)
            }
            if let proposal {
                if proposal.files.isEmpty {
                    ContentUnavailableView("Nessun file modificato", systemImage: "doc.text")
                } else {
                    DiffFilesView(files: proposal.files)
                }
            } else if let error {
                ContentUnavailableView("Diff non disponibile", systemImage: "exclamationmark.triangle", description: Text(error))
            } else {
                ProgressView("Caricamento del diff…")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .padding(20)
        .frame(minWidth: 650, idealWidth: 800, minHeight: 420, idealHeight: 520)
        .task {
            do {
                switch selection {
                case let .branch(branch):
                    proposal = try await workspace.fetchBranchDiff(projectID: projectID, branchID: branch.id)
                case let .commit(commit):
                    proposal = try await workspace.fetchCommitDiff(projectID: projectID, hash: commit.hash)
                }
            } catch {
                if !Task.isCancelled { self.error = error.localizedDescription }
            }
        }
    }
}
