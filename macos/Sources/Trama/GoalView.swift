import SwiftUI

struct GoalView: View {
    @ObservedObject var workspace: Workspace
    @Environment(\.dismiss) private var dismiss
    @State private var prompt = ""
    @State private var selectedPath: String?
    @State private var confirmDiscard = false
    @State private var confirmFailedTests = false
    @State private var command = ""
    @State private var agentID = "codex"
    @State private var tab: Tab = .summary

    private enum Tab: String, CaseIterable {
        case summary = "Riepilogo"
        case diff = "Diff"
        case tests = "Test"
        case activity = "Attività"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                Text(workspace.goal?.state == .review ? "Revisione del task" : "Task")
                    .font(.title2.weight(.semibold))
                Spacer()
                if workspace.busy { ProgressView().controlSize(.small) }
                Button("Chiudi") { dismiss() }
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
        .onChange(of: workspace.proposal?.revision, initial: true) {
            let files = workspace.proposal?.files ?? []
            if !files.contains(where: { $0.path == selectedPath }) { selectedPath = files.first?.path }
        }
        .alert("Scartare la proposta?", isPresented: $confirmDiscard) {
            Button("Annulla", role: .cancel) {}
            Button("Scarta proposta", role: .destructive) { workspace.discardProposal() }
        } message: {
            Text("Trama eliminerà la copia di lavoro temporanea e le modifiche della proposta.")
        }
        .alert("Test non superati", isPresented: $confirmFailedTests) {
            Button("Annulla", role: .cancel) {}
            Button("Accetta comunque") { workspace.acceptProposal(confirmFailedTests: true) }
        } message: {
            Text("L’ultimo test eseguito sul diff in revisione non è riuscito.")
        }
    }

    private var form: some View {
        VStack(alignment: .leading, spacing: 10) {
            if workspace.agents.isEmpty && workspace.goalError == nil {
                ProgressView("Ricerca degli agenti…").controlSize(.small)
            } else if !workspace.agents.isEmpty {
                Picker("Agente", selection: $agentID) {
                    ForEach(workspace.agents) { agent in
                        Text(agent.available ? agent.name : "\(agent.name) (non disponibile)").tag(agent.id)
                    }
                }
                .disabled(workspace.busy)
            }
            Text("Descrivi l’obiettivo")
                .font(.headline)
            TextEditor(text: $prompt)
                .font(.body)
                .padding(6)
                .overlay { RoundedRectangle(cornerRadius: 6).strokeBorder(.quaternary) }
                .accessibilityLabel("Descrizione dell’obiettivo")
                .disabled(workspace.busy)
            Text(agentHelp)
                .foregroundStyle(.secondary)
            if workspace.hasChanges {
                Text("Salva il file aperto o scarta le modifiche prima di avviare l’obiettivo.")
                    .foregroundStyle(.secondary)
            }
            if prompt.utf8.count > 4096 {
                Text("Riduci l’obiettivo a 4096 byte o meno.")
                    .foregroundStyle(.secondary)
            }
            HStack {
                Spacer()
                Button("Avvia task") { workspace.startGoal(prompt: prompt, agent: agentID) }
                    .buttonStyle(.borderedProminent)
                    .disabled(workspace.busy || workspace.hasChanges || selectedAgent?.available != true ||
                              prompt.utf8.count > 4096 || prompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
        }
    }

    private var selectedAgent: AgentOption? { workspace.agents.first { $0.id == agentID } }

    private var agentHelp: String {
        if let message = selectedAgent?.message { return message }
        if agentID == "demo" { return "Il dimostrativo scrive l’obiettivo in un file Markdown nella copia temporanea." }
        return "Codex usa la sessione della CLI e lavora nella copia Git temporanea. Le modifiche vengono sottoposte a revisione."
    }

    private func activity(_ goal: GoalInfo) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(goal.prompt).font(.headline).lineLimit(4).textSelection(.enabled)
            Label("\(goal.agentName) · \(goal.branch)", systemImage: "arrow.triangle.branch")
                .font(.callout).foregroundStyle(.secondary)
            GoalActivityView(events: goal.activity ?? [], followsLatest: true)
            HStack {
                if workspace.goalError != nil {
                    Button("Aggiorna attività") { workspace.reloadActivity() }
                }
                Spacer()
                Button(goal.stopRequested == true ? "Interruzione in corso…" : "Interrompi", role: .destructive) {
                    workspace.cancelGoal()
                }
                .disabled(workspace.busy || goal.stopRequested == true)
            }
        }
    }

    private func review(_ goal: GoalInfo) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Picker("Sezione della revisione", selection: $tab) {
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
                            ContentUnavailableView("Nessuna modifica da integrare", systemImage: "doc")
                        } else {
                            fileDiff(proposal.files)
                        }
                    } else if workspace.busy {
                        ProgressView("Caricamento del diff…")
                    } else {
                        ContentUnavailableView("Diff da caricare", systemImage: "doc.text.magnifyingglass")
                    }
                case .tests:
                    tests(goal)
                case .activity:
                    GoalActivityView(events: goal.activity ?? [])
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)

            if workspace.hasChanges {
                Text("Salva o scarta le modifiche nell’editor prima di accettare la proposta.")
                    .foregroundStyle(.secondary)
            }
            HStack {
                Button("Aggiorna diff", systemImage: "arrow.clockwise") { workspace.refreshProposal() }
                    .disabled(workspace.busy)
                Spacer()
                Button("Scarta proposta", role: .destructive) { confirmDiscard = true }
                    .disabled(workspace.busy)
                Button("Accetta proposta") {
                    if let verification = goal.verification, verification.revision == workspace.proposal?.revision,
                       verification.status != .passed {
                        confirmFailedTests = true
                    } else {
                        workspace.acceptProposal()
                    }
                }
                    .buttonStyle(.borderedProminent)
                    .disabled(workspace.busy || workspace.hasChanges || workspace.proposal?.files.isEmpty != false)
            }
        }
    }

    private func tests(_ goal: GoalInfo) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Comando nella copia di lavoro temporanea").font(.callout.weight(.medium))
            HStack {
                TextField("es. go test ./...", text: $command)
                    .textFieldStyle(.roundedBorder)
                    .font(.body.monospaced())
                    .disabled(workspace.busy)
                    .accessibilityLabel("Comando di test")
                Button(workspace.verifying ? "Test in corso…" : "Esegui test") { workspace.verifyProposal(command: command) }
                    .disabled(workspace.busy || workspace.proposal == nil ||
                              command.utf8.count > 4096 || command.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            }
            ScrollView {
                VerificationDetails(verification: goal.verification, revision: workspace.proposal?.revision)
                    .projectCard()
            }
        }
    }

    private func fileDiff(_ files: [ChangedFile]) -> some View {
        HSplitView {
            List(files, selection: $selectedPath) { file in
                VStack(alignment: .leading, spacing: 3) {
                    Text(file.path).lineLimit(2)
                    Text(file.statusLabel)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                .tag(file.path)
            }
            .accessibilityLabel("File modificati")
            .frame(minWidth: 155, idealWidth: 185, maxWidth: 260)

            if let file = files.first(where: { $0.path == selectedPath }) {
                ScrollView([.horizontal, .vertical]) {
                    Text(verbatim: file.patch)
                        .font(.system(.caption, design: .monospaced))
                        .textSelection(.enabled)
                        .padding(12)
                }
                .accessibilityLabel("Diff di \(file.path)")
                .frame(minWidth: 290, maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
                .background(.background)
            } else {
                ContentUnavailableView("Seleziona un file", systemImage: "doc.text")
                    .frame(minWidth: 290)
            }
        }
        .frame(minHeight: 200)
        .overlay { RoundedRectangle(cornerRadius: 6).strokeBorder(.quaternary) }
    }

    private func result(_ goal: GoalInfo) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            if let commit = goal.commit {
                Label("Proposta integrata in \(goal.branch)", systemImage: "checkmark.circle")
                    .font(.headline)
                Text(commit)
                    .font(.caption.monospaced())
                    .textSelection(.enabled)
            } else {
                Label("Proposta scartata", systemImage: "trash")
                    .font(.headline)
            }
            if let warning = goal.warning {
                Label(warning, systemImage: "exclamationmark.triangle")
            }
            Spacer()
            Button("Nuovo obiettivo") {
                prompt = ""
                workspace.newGoal()
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
