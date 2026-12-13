import AppKit
import SwiftUI

enum GitPaneTab: Hashable {
    case commits, branches
}

struct GitPane: View {
    @ObservedObject var workspace: Workspace
    let project: ProjectSnapshot
    @Binding var tab: GitPaneTab
    @Binding var selectedBranch: String?
    @Binding var selectedCommit: String?
    @Binding var showsProjectFiles: Bool
    @State private var mergeBranch: GitProposalBranch?

    private var branches: [GitProposalBranch] { project.proposals ?? [] }
    private var commits: [GitCommit] { project.commits ?? [] }

    private var selection: GitDiffSelection? {
        switch tab {
        case .branches: branches.first { $0.id == selectedBranch }.map(GitDiffSelection.branch)
        case .commits: commits.first { $0.hash == selectedCommit }.map(GitDiffSelection.commit)
        }
    }

    var body: some View {
        VStack(spacing: 0) {
            header
            Divider()
            if showsProjectFiles {
                FileBrowserView(workspace: workspace)
            } else {
                HSplitView {
                    revisions.frame(minWidth: 170, idealWidth: 252, maxWidth: 325, maxHeight: .infinity)
                    preview.frame(minWidth: 320, maxWidth: .infinity, maxHeight: .infinity)
                }
            }
        }
        .onChange(of: branches.map(\.id), initial: true) {
            if !branches.contains(where: { $0.id == selectedBranch }) {
                selectedBranch = (branches.first { $0.status != .merged } ?? branches.first)?.id
            }
        }
        .onChange(of: commits.map(\.hash), initial: true) {
            if !commits.contains(where: { $0.hash == selectedCommit }) { selectedCommit = commits.first?.hash }
        }
        .alert("Integrare la proposta?", isPresented: showMerge, presenting: mergeBranch) { branch in
            Button("Annulla", role: .cancel) {}
            Button("Esegui merge") { workspace.mergeBranch(branch) }
        } message: { branch in
            Text("Trama integrerà il commit revisionato di \(branch.branch) in \(branch.target).")
        }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 9) {
            HStack(spacing: 12) {
                if showsProjectFiles {
                    Button("Torna al repository", systemImage: "chevron.left") { showsProjectFiles = false }
                }
                Text(showsProjectFiles ? "File del progetto" : "Repository")
                    .font(.title2.weight(.semibold)).lineLimit(1)
                Spacer(minLength: 4)
                if !showsProjectFiles {
                    Label(project.branch == "(detached)" ? "HEAD staccato" : project.branch, systemImage: "arrow.triangle.branch")
                        .font(.callout).foregroundStyle(.secondary).lineLimit(1)
                        .truncationMode(.middle).help(project.branch)
                    Button {
                        showsProjectFiles = true
                    } label: {
                        HStack(spacing: 5) {
                            Label("File del progetto", systemImage: "folder")
                            if workspace.hasChanges {
                                Circle().fill(.orange).frame(width: 6, height: 6)
                                    .accessibilityLabel("Modifiche non salvate")
                            }
                        }
                    }
                    .fixedSize()
                }
            }
            if !showsProjectFiles, let message = workspace.gitMessage {
                Label(message, systemImage: "checkmark.circle").font(.caption).foregroundStyle(.secondary)
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .background(Color(nsColor: .windowBackgroundColor))
    }

    private var revisions: some View {
        VStack(spacing: 0) {
            Picker("Cronologia Git", selection: $tab) {
                Text("Branch (\(branches.count))").tag(GitPaneTab.branches)
                Text("Commit").tag(GitPaneTab.commits)
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .padding(10)
            Divider()
            if tab == .branches { branchList }
            else { commitList }
        }
        .background(Color(nsColor: .controlBackgroundColor))
    }

    @ViewBuilder private var branchList: some View {
        if project.proposals == nil {
            emptyList("Branch non disponibili")
        } else if branches.isEmpty {
            emptyList("Nessun branch dei task")
        } else {
            List(branches, selection: $selectedBranch) { branch in
                VStack(alignment: .leading, spacing: 4) {
                    Text(title(for: branch)).font(.callout.weight(.medium)).lineLimit(2)
                    Text(branch.branch).font(.caption.monospaced()).lineLimit(1).truncationMode(.middle).help(branch.branch)
                    Label(branch.status.label, systemImage: branch.status == .merged ? "checkmark.circle" : "arrow.triangle.branch")
                        .font(.caption).foregroundStyle(.secondary).lineLimit(1)
                }
                .padding(.vertical, 5)
                .tag(branch.id)
            }
            .listStyle(.plain)
            .accessibilityLabel("Branch dei task")
        }
    }

    @ViewBuilder private var commitList: some View {
        if project.commits == nil {
            emptyList("Cronologia non disponibile")
        } else if commits.isEmpty {
            emptyList("Nessun commit")
        } else {
            List(commits, id: \.hash, selection: $selectedCommit) { commit in
                VStack(alignment: .leading, spacing: 4) {
                    Text(commit.subject).font(.callout.weight(.medium)).lineLimit(2)
                    HStack(spacing: 6) {
                        Text(commit.hash.prefix(8)).monospaced().fixedSize()
                        Text(commit.author).lineLimit(1)
                    }
                    .font(.caption).foregroundStyle(.secondary)
                }
                .padding(.vertical, 5)
                .tag(commit.hash)
            }
            .listStyle(.plain)
            .accessibilityLabel("Commit del ramo aperto")
        }
    }

    @ViewBuilder private var preview: some View {
        if let selection {
            VStack(spacing: 0) {
                switch selection {
                case let .branch(branch): branchHeader(branch)
                case let .commit(commit): commitHeader(commit)
                }
                Divider()
                GitDiffPreview(workspace: workspace, projectID: project.id, selection: selection)
                    .id(selection.id)
            }
        } else {
            emptyPreview
                .background(Color(nsColor: .textBackgroundColor))
        }
    }

    @ViewBuilder private var emptyPreview: some View {
        if tab == .branches && branches.isEmpty {
            ContentUnavailableView {
                Label("Nessun branch da visualizzare", systemImage: "arrow.triangle.branch")
            } description: {
                if project.proposals != nil { Text("I branch compaiono qui dopo l’accettazione dei task.") }
            } actions: {
                if !commits.isEmpty { Button("Mostra commit") { tab = .commits } }
            }
        } else if tab == .commits && commits.isEmpty {
            ContentUnavailableView("Cronologia senza commit da visualizzare", systemImage: "clock")
        } else {
            ContentUnavailableView(tab == .branches ? "Seleziona un branch" : "Seleziona un commit", systemImage: "doc.text.magnifyingglass")
        }
    }

    private func branchHeader(_ branch: GitProposalBranch) -> some View {
        VStack(alignment: .leading, spacing: 7) {
            HStack(alignment: .top, spacing: 10) {
                VStack(alignment: .leading, spacing: 5) {
                    Text(title(for: branch)).font(.headline).lineLimit(2)
                    Text("\(branch.branch) → \(branch.target)")
                        .font(.caption.monospaced()).foregroundStyle(.secondary)
                        .lineLimit(1).truncationMode(.middle).help("\(branch.branch) → \(branch.target)")
                }
                Spacer(minLength: 0)
                if branch.status == .missing {
                    Button("Ripristina") { workspace.restoreBranch(branch) }
                        .disabled(workspace.busy)
                } else if branch.status != .merged {
                    Button("Merge") { mergeBranch = branch }
                        .buttonStyle(.borderedProminent)
                        .disabled(branch.status != .ready || workspace.busy || workspace.hasChanges || project.dirty)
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
            Text(branchStatus(branch)).font(.caption).foregroundStyle(.secondary)
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(nsColor: .windowBackgroundColor))
    }

    private func commitHeader(_ commit: GitCommit) -> some View {
        HStack(alignment: .top, spacing: 10) {
            VStack(alignment: .leading, spacing: 5) {
                Text(commit.subject).font(.headline).lineLimit(2)
                HStack(spacing: 8) {
                    Text(commit.hash.prefix(8)).monospaced().help(commit.hash).fixedSize()
                    Text(commit.author).lineLimit(1)
                    if let date = try? Date(commit.date, strategy: .iso8601) {
                        Text(date, format: .dateTime.day().month().hour().minute()).lineLimit(1)
                    }
                }
                .font(.caption).foregroundStyle(.secondary)
            }
            Spacer(minLength: 0)
            Button("Copia hash", systemImage: "doc.on.doc") { copy(commit.hash) }
                .labelStyle(.iconOnly).help("Copia hash del commit")
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(nsColor: .windowBackgroundColor))
    }

    private var showMerge: Binding<Bool> {
        Binding(get: { mergeBranch != nil }, set: { if !$0 { mergeBranch = nil } })
    }

    private func title(for branch: GitProposalBranch) -> String {
        workspace.tasks.first { $0.id == branch.id }?.prompt ?? branch.branch
    }

    private func branchStatus(_ branch: GitProposalBranch) -> String {
        if branch.status == .ready {
            if workspace.hasChanges { return "Salva o scarta il testo aperto prima del merge." }
            if project.dirty { return "Il ramo di destinazione contiene modifiche locali." }
        }
        return branch.status.label
    }

    private func emptyList(_ message: String) -> some View {
        Text(message)
            .font(.callout)
            .foregroundStyle(.secondary)
            .padding(12)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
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
        case let .branch(branch): "branch:\(branch.id):\(branch.commit)"
        case let .commit(commit): "commit:\(commit.hash)"
        }
    }
}

private struct GitDiffPreview: View {
    let workspace: Workspace
    let projectID: String
    let selection: GitDiffSelection
    @State private var proposal: Proposal?
    @State private var error: String?
    @State private var attempt = 0

    var body: some View {
        Group {
            if let proposal {
                if proposal.files.isEmpty {
                    ContentUnavailableView("Nessun file modificato", systemImage: "doc.text")
                } else {
                    DiffFilesView(files: proposal.files, layout: .inline)
                }
            } else if let error {
                ContentUnavailableView {
                    Label("Diff non disponibile", systemImage: "exclamationmark.triangle")
                } description: {
                    Text(error)
                } actions: {
                    Button("Riprova") { attempt += 1 }
                }
            } else {
                ProgressView("Caricamento del diff…").controlSize(.small)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Color(nsColor: .textBackgroundColor))
        .task(id: attempt) {
            error = nil
            do {
                let result: Proposal
                switch selection {
                case let .branch(branch):
                    result = try await workspace.fetchBranchDiff(projectID: projectID, branchID: branch.id)
                case let .commit(commit):
                    result = try await workspace.fetchCommitDiff(projectID: projectID, hash: commit.hash)
                }
                if !Task.isCancelled { proposal = result }
            } catch {
                if !Task.isCancelled { self.error = error.localizedDescription }
            }
        }
    }
}
