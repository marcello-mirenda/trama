import AppKit
import SwiftUI

struct SupervisorMessage: Decodable, Identifiable {
    let id: String
    let role: String
    let text: String
    let time: Int64
    let agentId: String?
    let model: String?
    let taskIds: [String]?
}

struct SupervisorUpdate: Decodable, Identifiable {
    let id: String
    let time: Int64
    let taskId: String
    let taskTitle: String
    let kind: String
    let text: String
    let model: String?
    let state: String?

    var icon: String {
        switch kind {
        case "subagent": state == "succeeded" ? "person.crop.circle.badge.checkmark" : "person.crop.circle"
        case "routing": "cpu"
        case "check": "testtube.2"
        case "error": "exclamationmark.triangle"
        case "message": "text.bubble"
        default: "circle.dotted"
        }
    }

    var color: Color {
        if ["failed", "interrupted", "unknown"].contains(state ?? "") || kind == "error" { return TramaTheme.warning }
        if ["completed", "succeeded", "passed", "accepted"].contains(state ?? "") { return TramaTheme.success }
        return TramaTheme.muted
    }
}

struct SupervisorSnapshot: Decodable {
    let createdAt: Int64
    let pending: Bool
    let messages: [SupervisorMessage]
    let updates: [SupervisorUpdate]
    let tasks: [GoalInfo]
}

private enum SupervisorEntry: Identifiable {
    case turn(SupervisorMessage)
    case update(SupervisorUpdate)

    var id: String {
        switch self {
        case let .turn(message): "turn/\(message.id)"
        case let .update(update): "update/\(update.id)"
        }
    }

    var time: Int64 {
        switch self {
        case let .turn(message): message.time
        case let .update(update): update.time
        }
    }
}

struct SupervisorView: View {
    @ObservedObject var workspace: Workspace
    let openTask: (String) -> Void
    @AppStorage("supervisorAgent") private var agentID = "codex"
    @State private var draft = ""
    @State private var requestID = UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
    @FocusState private var composerFocused: Bool

    private var workers: [AgentOption] {
        workspace.agents.filter { $0.id == "codex" || $0.id == "claude" }
    }

    private var entries: [SupervisorEntry] {
        guard let state = workspace.supervisor else { return [] }
        return (state.messages.map(SupervisorEntry.turn) + state.updates.map(SupervisorEntry.update))
            .sorted { $0.time == $1.time ? $0.id < $1.id : $0.time < $1.time }
    }

    private var activeTasks: [GoalInfo] {
        workspace.tasks.filter { $0.state == .running || $0.state == .review }
    }

    private var responding: Bool { workspace.supervisorSending || workspace.supervisor?.pending == true }
    private var canSend: Bool {
        !responding && !workspace.hasChanges && workspace.supervisor != nil &&
        workers.contains { $0.id == agentID && $0.available } &&
        !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && draft.utf8.count <= 4096
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
            if !activeTasks.isEmpty { taskStrip }
            TramaDivider()
            conversation
            TramaDivider()
            composer
        }
        .background(TramaTheme.canvas)
        .task(id: workspace.project?.id) { await workspace.loadAgents() }
        .onChange(of: workers.map { $0.id + String($0.available) }, initial: true) {
            if !workers.contains(where: { $0.id == agentID && $0.available }),
               let first = workers.first(where: { $0.available }) { agentID = first.id }
        }
        .onChange(of: workspace.project?.id) {
            draft = ""
            resetRequest()
        }
    }

    private var header: some View {
        HStack(spacing: 10) {
            Image(systemName: "person.2.wave.2")
                .foregroundStyle(TramaTheme.accent)
                .font(.system(size: 19))
            VStack(alignment: .leading, spacing: 4) {
                Text("Supervisor").font(TramaTheme.emphasis)
                Text(responding ? "Coordinating…" : "\(workspace.tasks.filter { $0.state == .running }.count) running · \(workspace.tasks.filter { $0.state == .review }.count) awaiting review")
                    .foregroundStyle(TramaTheme.muted)
            }
            Spacer()
            if responding { ProgressView().controlSize(.small) }
            if !workers.isEmpty {
                Picker("Agent", selection: $agentID) {
                    ForEach(workers) { worker in
                        Text(worker.available ? worker.name : "\(worker.name) (unavailable)").tag(worker.id)
                    }
                }
                .labelsHidden()
                .fixedSize()
                .disabled(responding)
                .accessibilityLabel("Supervisor agent")
            }
        }
        .padding(16)
        .background(TramaTheme.panel)
    }

    private var taskStrip: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 8) {
                ForEach(activeTasks) { task in
                    Button { openTask(task.id) } label: {
                        HStack(spacing: 7) {
                            Image(systemName: task.statusIcon).foregroundStyle(task.state == .running ? TramaTheme.accent : TramaTheme.muted)
                            VStack(alignment: .leading, spacing: 3) {
                                Text(task.displayTitle).lineLimit(1).font(TramaTheme.emphasis)
                                Text(task.statusLabel + " · " + task.agentName).foregroundStyle(TramaTheme.muted)
                            }
                        }
                        .frame(maxWidth: 200, alignment: .leading)
                        .padding(8)
                        .background(TramaTheme.raised, in: RoundedRectangle(cornerRadius: 4))
                    }
                    .buttonStyle(.plain)
                    .help(task.displayTitle)
                }
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 8)
        }
        .background(TramaTheme.panel)
    }

    private var conversation: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 16) {
                    if entries.isEmpty {
                        VStack(alignment: .leading, spacing: 10) {
                            Text("What are we working on?").font(.system(size: 24, weight: .medium))
                            Text("Tell me what you need, or ask about the progress of a task. I’ll coordinate the workers and keep you updated.")
                                .foregroundStyle(TramaTheme.muted)
                                .fixedSize(horizontal: false, vertical: true)
                            if workspace.supervisor == nil { ProgressView().controlSize(.small) }
                        }
                        .padding(.vertical, 32)
                    }
                    ForEach(entries) { entry in
                        Group {
                            switch entry {
                            case let .turn(message): messageRow(message)
                            case let .update(update): updateRow(update)
                            }
                        }
                        .id(entry.id)
                    }
                    if responding {
                        HStack(spacing: 7) {
                            ProgressView().controlSize(.small)
                            Text("Supervisor is preparing a response…").foregroundStyle(TramaTheme.muted)
                        }
                    }
                    Color.clear.frame(height: 1).id("bottom")
                }
                .padding(20)
                .frame(maxWidth: 850, alignment: .leading)
                .frame(maxWidth: .infinity)
            }
            .onChange(of: entries.last?.id, initial: true) { proxy.scrollTo("bottom", anchor: .bottom) }
            .onChange(of: responding) { proxy.scrollTo("bottom", anchor: .bottom) }
        }
    }

    private func messageRow(_ message: SupervisorMessage) -> some View {
        let user = message.role == "user"
        return VStack(alignment: .leading, spacing: 7) {
            HStack(spacing: 8) {
                Image(systemName: user ? "person.crop.circle" : "person.2.wave.2")
                    .foregroundStyle(user ? TramaTheme.muted : TramaTheme.accent)
                Text(user ? "You" : "Supervisor").font(TramaTheme.emphasis)
                if let model = message.model, !model.isEmpty { Text("Selected · \(model)").foregroundStyle(TramaTheme.muted) }
                Spacer()
                timestamp(message.time)
            }
            if user {
                Text(verbatim: message.text)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
            } else {
                MarkdownReport(markdown: message.text, showsTitle: true)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if let ids = message.taskIds, !ids.isEmpty {
                ForEach(Array(Set(ids)).sorted(), id: \.self) { id in
                    Button { openTask(id) } label: {
                        Label(workspace.tasks.first(where: { $0.id == id })?.displayTitle ?? "Open task", systemImage: "arrow.up.right.square")
                            .lineLimit(1)
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(TramaTheme.accent)
                }
            }
        }
        .padding(13)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(user ? TramaTheme.raised : TramaTheme.panel, in: RoundedRectangle(cornerRadius: 6))
        .overlay { RoundedRectangle(cornerRadius: 6).strokeBorder(TramaTheme.border) }
        .padding(.leading, user ? 32 : 0)
        .padding(.trailing, user ? 0 : 32)
    }

    private func updateRow(_ update: SupervisorUpdate) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: update.icon)
                .foregroundStyle(update.color)
                .frame(width: 20)
            VStack(alignment: .leading, spacing: 5) {
                HStack {
                    Text("Supervisor update").foregroundStyle(TramaTheme.muted)
                    Spacer()
                    timestamp(update.time)
                }
                Button { openTask(update.taskId) } label: {
                    Label(update.taskTitle, systemImage: "arrow.up.right.square")
                        .lineLimit(1)
                }
                .buttonStyle(.plain)
                .font(TramaTheme.emphasis)
                .foregroundStyle(TramaTheme.accent)
                Text(update.text).fixedSize(horizontal: false, vertical: true).textSelection(.enabled)
                if let model = update.model { Text(model).foregroundStyle(TramaTheme.muted) }
            }
        }
        .padding(.leading, 7)
        .padding(.trailing, 22)
    }

    private func timestamp(_ time: Int64) -> some View {
        Text(Date(timeIntervalSince1970: Double(time)/1000), format: .dateTime.month(.abbreviated).day().hour().minute())
            .foregroundStyle(TramaTheme.muted)
    }

    private var composer: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let error = workspace.supervisorError {
                Label(error, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(TramaTheme.warning)
            }
            if workspace.hasChanges {
                Text("Save your open file before sending a request.").foregroundStyle(TramaTheme.warning)
            } else if !workers.isEmpty && !workers.contains(where: { $0.available }) {
                Text("Install or sign in to Codex or Claude Code to use the supervisor.").foregroundStyle(TramaTheme.warning)
            }
            HStack(alignment: .bottom, spacing: 10) {
                TextField("Message the supervisor…", text: $draft, axis: .vertical)
                    .lineLimit(2...6)
                    .textFieldStyle(.plain)
                    .padding(10)
                    .background(TramaTheme.editor, in: RoundedRectangle(cornerRadius: 4))
                    .overlay { RoundedRectangle(cornerRadius: 4).strokeBorder(TramaTheme.border) }
                    .focused($composerFocused)
                    .onSubmit(send)
                    .onKeyPress(.return, phases: [.down, .repeat]) { press in
                        let editor = NSApp.keyWindow?.firstResponder as? NSTextView
                        if editor?.hasMarkedText() == true { return .ignored }
                        if press.modifiers == .shift, let editor {
                            editor.insertNewlineIgnoringFieldEditor(nil)
                            return .handled
                        }
                        guard press.modifiers.isEmpty else { return .ignored }
                        if press.phase == .down { send() }
                        return .handled
                    }
                    .onChange(of: draft) { resetRequest() }
                    .accessibilityLabel("Message the supervisor")
                Button { send() } label: { Label("Send", systemImage: "arrow.up") }
                    .buttonStyle(TramaButtonStyle.primary)
                    .keyboardShortcut(.return, modifiers: .command)
                    .disabled(!canSend)
            }
        }
        .padding(16)
        .background(TramaTheme.panel)
    }

    private func resetRequest() {
        requestID = UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
    }

    private func send() {
        guard canSend else { return }
        let message = draft
        let id = requestID
        Task {
            if await workspace.sendSupervisor(id: id, message: message, agent: agentID), draft == message {
                draft = ""
                composerFocused = true
            }
        }
    }
}
