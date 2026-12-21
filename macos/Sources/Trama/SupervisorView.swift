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
    let attachments: [SupervisorAttachment]?
}

struct SupervisorAttachment: Codable, Equatable, Hashable {
    let name: String
    let content: String

    static let maxCount = 4
    static let maxBytes = 16 * 1024
}

struct SupervisorDraft {
    var text = "" {
        didSet { if text != oldValue { resetID() } }
    }
    var attachments: [SupervisorAttachment] = [] {
        didSet { if attachments != oldValue { resetID() } }
    }
    private(set) var id = UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()

    private mutating func resetID() {
        id = UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
    }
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
    case updates([SupervisorUpdate])

    var id: String {
        switch self {
        case let .turn(message): "turn/\(message.id)"
        case let .updates(updates): "update/\(updates[0].id)"
        }
    }
}

struct SupervisorView: View {
    @ObservedObject var workspace: Workspace
    @Binding var draft: SupervisorDraft
    let openTask: (String) -> Void
    let openFile: (String) -> Void
    @AppStorage("supervisorAgent") private var agentID = "codex"
    @AppStorage("supervisorInspector") private var showsInspector = true
    @State private var attachmentError: String?
    @State private var referenceRange: NSRange?
    @State private var referenceQuery = ""
    @State private var referenceSelection = 0
    @State private var insertedReferenceText: String?
    @FocusState private var composerFocused: Bool

    private var workers: [AgentOption] {
        workspace.agents.filter { $0.id == "codex" || $0.id == "claude" }
    }

    private var entries: [SupervisorEntry] {
        guard let state = workspace.supervisor else { return [] }
        var result: [SupervisorEntry] = []
        var remaining = ArraySlice(state.updates.sorted { $0.time == $1.time ? $0.id < $1.id : $0.time < $1.time })
        func appendUpdates(before time: Int64) {
            let batch = remaining.prefix { $0.time < time }
            remaining = remaining.dropFirst(batch.count)
            let groups = Dictionary(grouping: batch, by: \.taskId)
            var seen = Set<String>()
            for update in batch where seen.insert(update.taskId).inserted {
                if let group = groups[update.taskId] { result.append(.updates(group)) }
            }
        }
        for message in state.messages {
            appendUpdates(before: message.time)
            result.append(.turn(message))
        }
        appendUpdates(before: Int64.max)
        return result
    }

    private var activeTasks: [GoalInfo] {
        workspace.tasks.filter { $0.state.isOpen || $0.state == .queued || $0.state == .planned }
    }

    private var responding: Bool { workspace.supervisorSending || workspace.supervisor?.pending == true }
    private var canSend: Bool {
        !responding && !workspace.hasChanges && workspace.supervisor != nil &&
        workers.contains { $0.id == agentID && $0.available } &&
        !draft.text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && draft.text.utf8.count <= 4096
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            header
            TramaDivider()
            if showsInspector {
                HSplitView {
                    chat.frame(minWidth: 315, maxWidth: .infinity)
                    inspector.frame(minWidth: 210, idealWidth: 265, maxWidth: 340)
                }
            } else {
                chat
            }
        }
        .background(TramaTheme.canvas)
        .task(id: workspace.project?.id) { await workspace.loadAgents() }
        .onChange(of: workers.map { $0.id + String($0.available) }, initial: true) {
            if !workers.contains(where: { $0.id == agentID && $0.available }),
               let first = workers.first(where: { $0.available }) { agentID = first.id }
        }
        .onChange(of: workspace.project?.id) {
            clearAutocomplete()
            attachmentError = nil
        }
    }

    private var chat: some View {
        VStack(spacing: 0) {
            conversation
            TramaDivider()
            composer
        }
        .font(.system(size: 13))
    }

    private var header: some View {
        HStack(spacing: 10) {
            Image(systemName: "person.2.wave.2")
                .foregroundStyle(TramaTheme.accent)
                .font(.system(size: 19))
            VStack(alignment: .leading, spacing: 4) {
                Text("Supervisor").font(.headline)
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
            Button {
                showsInspector.toggle()
            } label: {
                Image(systemName: "sidebar.right")
            }
            .help(showsInspector ? "Hide task inspector" : "Show task inspector")
            .accessibilityLabel(showsInspector ? "Hide task inspector" : "Show task inspector")
        }
        .padding(16)
        .background(TramaTheme.panel)
    }

    private var inspector: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                Text("Project activity").font(.headline)
                if activeTasks.isEmpty {
                    Text("No open tasks").foregroundStyle(TramaTheme.muted)
                }
                ForEach([GoalInfo.State.review, .running, .queued, .planned], id: \.self) { state in
                    let tasks = activeTasks.filter { $0.state == state }
                    if !tasks.isEmpty {
                        VStack(alignment: .leading, spacing: 8) {
                            Label("\(state.label) · \(tasks.count)", systemImage: state.icon)
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(TramaTheme.muted)
                            ForEach(tasks) { task in
                                inspectorTask(task)
                            }
                        }
                    }
                }
            }
            .padding(14)
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .font(.system(size: 12))
        .background(TramaTheme.panel)
    }

    private func inspectorTask(_ task: GoalInfo) -> some View {
        let subagents = (task.activity ?? []).filter { $0.kind == "subagent" }
        return Button { openTask(task.id) } label: {
            VStack(alignment: .leading, spacing: 7) {
                HStack(alignment: .top) {
                    Text(task.displayTitle).font(.subheadline.weight(.semibold)).lineLimit(3)
                    Spacer(minLength: 4)
                    Image(systemName: "arrow.up.right").foregroundStyle(TramaTheme.muted)
                }
                Label(task.statusLabel + " · " + (task.agentId == nil ? "Unassigned" : task.agentName), systemImage: task.statusIcon)
                    .foregroundStyle(task.state == .running ? TramaTheme.accent : TramaTheme.muted)
                if let name = primaryModel(for: task) {
                    Text(name).font(.caption).foregroundStyle(TramaTheme.muted)
                }
                if task.state == .planned {
                    let blockers = workspace.blockers(for: task)
                    if !blockers.isEmpty {
                        Label(blockers.joined(separator: "\n"), systemImage: "link")
                            .foregroundStyle(TramaTheme.warning).lineLimit(3)
                    }
                }
                ForEach(subagents) { worker in
                    HStack(alignment: .top, spacing: 5) {
                        Image(systemName: worker.state == .running ? "circle.dotted" : "person.crop.circle")
                        VStack(alignment: .leading, spacing: 2) {
                            Text(worker.message).lineLimit(2)
                            Text(worker.state?.label ?? "Assigned").foregroundStyle(TramaTheme.muted)
                            if let model = worker.model ?? worker.requestedModel {
                                Text(model).font(.caption)
                            }
                        }
                    }
                    .foregroundStyle(worker.state == .failed ? TramaTheme.failure : TramaTheme.muted)
                }
                if subagents.isEmpty {
                    ForEach(subagentUpdates(for: task.id)) { update in
                        Label(update.text, systemImage: update.icon)
                            .lineLimit(2)
                            .foregroundStyle(update.color)
                    }
                }
                if task.hasFailedChecks(revision: task.revision) && !task.checksRunning {
                    Label("Checks require attention", systemImage: "exclamationmark.triangle")
                        .foregroundStyle(TramaTheme.warning)
                }
            }
            .padding(10)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(TramaTheme.raised, in: RoundedRectangle(cornerRadius: 6))
        }
        .buttonStyle(.plain)
        .disabled(workspace.busy)
        .help(task.displayTitle)
    }

    private func subagentUpdates(for taskID: String) -> [SupervisorUpdate] {
        let updates = (workspace.supervisor?.updates ?? []).filter { $0.taskId == taskID && $0.kind == "subagent" }
        var seen = Set<String>()
        return updates.reversed().filter { update in
            // Each worker's start and finish share the same activity identifier.
            let worker = update.id.lastIndex(of: "/").map { String(update.id[..<$0]) } ?? update.id
            return seen.insert(worker).inserted
        }.reversed()
    }

    private func primaryModel(for task: GoalInfo) -> String? {
        if let model = task.activity?.last(where: { $0.kind == "status" && $0.model != nil })?.model {
            return model
        }
        if let routing = task.activity?.last(where: { $0.kind == "routing" && $0.message.contains("Primary agent") }) {
            return routing.model ?? routing.requestedModel
        }
        let update = workspace.supervisor?.updates.last {
            $0.taskId == task.id && $0.model != nil &&
            ($0.kind == "task" || ($0.kind == "routing" && $0.text.contains("Primary agent")))
        }
        return update?.model ?? task.execution?.primary.model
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
                            case let .updates(updates): updateGroup(updates)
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
            .onChange(of: workspace.supervisor?.messages.last?.id, initial: true) { proxy.scrollTo("bottom", anchor: .bottom) }
            .onChange(of: workspace.supervisor?.updates.last?.id) { proxy.scrollTo("bottom", anchor: .bottom) }
            .onChange(of: responding) { proxy.scrollTo("bottom", anchor: .bottom) }
        }
    }

    private func messageRow(_ message: SupervisorMessage) -> some View {
        let user = message.role == "user"
        return VStack(alignment: .leading, spacing: 7) {
            HStack(spacing: 8) {
                Image(systemName: user ? "person.crop.circle" : "person.2.wave.2")
                    .foregroundStyle(user ? TramaTheme.muted : TramaTheme.accent)
                Text(user ? "You" : "Supervisor").font(.subheadline.weight(.semibold))
                if let model = message.model, !model.isEmpty { Text("Selected · \(model)").foregroundStyle(TramaTheme.muted) }
                Spacer()
                timestamp(message.time)
            }
            MarkdownReport(markdown: message.text, showsTitle: true)
                .fixedSize(horizontal: false, vertical: true)
            ForEach(referencedFiles(in: message.text), id: \.self) { path in
                Button { openFile(path) } label: {
                    Label(path, systemImage: "doc.text")
                        .font(.caption).lineLimit(1).truncationMode(.middle)
                }
                .buttonStyle(.plain)
                .foregroundStyle(TramaTheme.accent)
                .help(path)
            }
            if let attachments = message.attachments {
                ForEach(Array(attachments.enumerated()), id: \.offset) { _, attachment in
                    DisclosureGroup {
                        Text(verbatim: attachment.content)
                            .font(TramaTheme.mono)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(8)
                            .background(TramaTheme.editor, in: RoundedRectangle(cornerRadius: 4))
                    } label: {
                        Label(attachment.name, systemImage: "paperclip")
                            .foregroundStyle(TramaTheme.muted)
                    }
                }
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

    @ViewBuilder private func updateGroup(_ updates: [SupervisorUpdate]) -> some View {
        if let latest = updates.last {
            DisclosureGroup {
                VStack(alignment: .leading, spacing: 12) {
                    ForEach(updates) { update in
                        HStack(alignment: .top, spacing: 8) {
                            Image(systemName: update.icon).foregroundStyle(update.color).frame(width: 16)
                            VStack(alignment: .leading, spacing: 4) {
                                HStack {
                                    if let model = update.model { Text(model).font(TramaTheme.font) }
                                    Spacer()
                                    timestamp(update.time)
                                }
                                .foregroundStyle(TramaTheme.muted)
                                Text(update.text).fixedSize(horizontal: false, vertical: true).textSelection(.enabled)
                            }
                        }
                    }
                    Button("Open task", systemImage: "arrow.up.right.square") { openTask(latest.taskId) }
                        .buttonStyle(.plain).foregroundStyle(TramaTheme.accent)
                }
                .padding(.top, 8)
            } label: {
                VStack(alignment: .leading, spacing: 5) {
                    HStack {
                        Text(latest.taskTitle).font(.subheadline.weight(.semibold)).lineLimit(1)
                        Spacer()
                        Text("\(updates.count) updates").font(.caption).foregroundStyle(TramaTheme.muted)
                    }
                    Label(latest.text, systemImage: latest.icon)
                        .lineLimit(2).foregroundStyle(latest.color)
                }
            }
            .padding(10)
            .background(TramaTheme.panel.opacity(0.7), in: RoundedRectangle(cornerRadius: 6))
        }
    }

    private func timestamp(_ time: Int64) -> some View {
        Text(Date(timeIntervalSince1970: Double(time)/1000), format: .dateTime.month(.abbreviated).day().hour().minute())
            .font(.caption)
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
            if let attachmentError {
                Label(attachmentError, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(TramaTheme.warning)
            }
            if draft.text.utf8.count > 4096 {
                Text("Messages can contain up to 4,096 bytes.").foregroundStyle(TramaTheme.warning)
            }
            if !draft.attachments.isEmpty {
                attachmentStrip
            }
            if referenceRange != nil { referenceSuggestions }
            HStack(alignment: .bottom, spacing: 10) {
                Button("Attach text files", systemImage: "paperclip", action: attachFiles)
                    .labelStyle(.iconOnly)
                    .buttonStyle(.borderless)
                    .disabled(responding || draft.attachments.count >= SupervisorAttachment.maxCount)
                    .help("Attach UTF-8 text files (up to 16 KiB total)")
                TextField("Message the supervisor… (@ for files)", text: $draft.text, axis: .vertical)
                    .lineLimit(2...6)
                    .textFieldStyle(.plain)
                    .padding(10)
                    .background(TramaTheme.editor, in: RoundedRectangle(cornerRadius: 4))
                    .overlay { RoundedRectangle(cornerRadius: 4).strokeBorder(TramaTheme.border) }
                    .focused($composerFocused)
                    .onSubmit { acceptReferenceOrSend() }
                    .onKeyPress(.upArrow) { moveReferenceSelection(-1) }
                    .onKeyPress(.downArrow) { moveReferenceSelection(1) }
                    .onKeyPress(.escape) {
                        guard referenceRange != nil else { return .ignored }
                        clearAutocomplete()
                        return .handled
                    }
                    .onKeyPress(.return, phases: [.down, .repeat]) { press in
                        let editor = NSApp.keyWindow?.firstResponder as? NSTextView
                        if editor?.hasMarkedText() == true { return .ignored }
                        if press.modifiers == .shift, let editor {
                            editor.insertNewlineIgnoringFieldEditor(nil)
                            return .handled
                        }
                        guard press.modifiers.isEmpty else { return .ignored }
                        if press.phase == .down { acceptReferenceOrSend() }
                        return .handled
                    }
                    .onChange(of: draft.text) { updateAutocomplete() }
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

    private var attachmentStrip: some View {
        ScrollView(.horizontal) {
            HStack(spacing: 8) {
                ForEach(Array(draft.attachments.enumerated()), id: \.offset) { index, attachment in
                    HStack(spacing: 5) {
                        Label(attachment.name, systemImage: "doc.text")
                            .lineLimit(1)
                        Button {
                            draft.attachments.remove(at: index)
                            attachmentError = nil
                        } label: {
                            Image(systemName: "xmark.circle.fill")
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel("Remove \(attachment.name)")
                    }
                    .padding(6)
                    .background(TramaTheme.raised, in: RoundedRectangle(cornerRadius: 5))
                }
            }
        }
        .font(.caption)
    }

    private func attachFiles() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = false
        panel.canChooseFiles = true
        panel.allowsMultipleSelection = true
        panel.prompt = "Attach"
        panel.message = "Choose up to four UTF-8 text files, totaling 16 KiB."
        guard panel.runModal() == .OK else { return }
        attachmentError = nil
        var files = draft.attachments
        var remaining = SupervisorAttachment.maxBytes - files.reduce(0) { $0 + $1.content.utf8.count }
        guard files.count + panel.urls.count <= SupervisorAttachment.maxCount else {
            attachmentError = "Attach up to four text files per message."
            return
        }
        for url in panel.urls {
            do {
                guard try url.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile == true else {
                    attachmentError = "\(url.lastPathComponent) must be a regular text file."
                    return
                }
                let handle = try FileHandle(forReadingFrom: url)
                defer { try? handle.close() }
                let data = try handle.read(upToCount: remaining + 1) ?? Data()
                guard data.count <= remaining else {
                    attachmentError = "Attachments can contain up to 16 KiB in total."
                    return
                }
                guard let content = String(data: data, encoding: .utf8), !content.contains("\0") else {
                    attachmentError = "\(url.lastPathComponent) must be a UTF-8 text file."
                    return
                }
                files.append(SupervisorAttachment(name: url.lastPathComponent, content: content))
                remaining -= data.count
            } catch {
                attachmentError = "Could not read \(url.lastPathComponent): \(error.localizedDescription)"
                return
            }
        }
        draft.attachments = files
        composerFocused = true
    }

    private var matchingFiles: [String] {
        Array((workspace.project?.files ?? []).lazy.filter {
            referenceQuery.isEmpty || $0.localizedStandardContains(referenceQuery)
        }.prefix(7))
    }

    private var referenceSuggestions: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text("Project files").font(.caption).foregroundStyle(TramaTheme.muted).padding(5)
            if matchingFiles.isEmpty {
                Text("No matching files").foregroundStyle(TramaTheme.muted).padding(5)
            }
            ForEach(Array(matchingFiles.enumerated()), id: \.element) { index, path in
                Button { insertReference(path) } label: {
                    Label(path, systemImage: "doc.text")
                        .lineLimit(1).truncationMode(.middle)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(6)
                        .background(referenceSelection == index ? TramaTheme.selection : .clear,
                                    in: RoundedRectangle(cornerRadius: 4))
                }
                .buttonStyle(.plain)
                .help(path)
            }
        }
        .padding(6)
        .background(TramaTheme.panel, in: RoundedRectangle(cornerRadius: 5))
        .overlay { RoundedRectangle(cornerRadius: 5).strokeBorder(TramaTheme.border) }
    }

    private func updateAutocomplete() {
        if draft.text == insertedReferenceText {
            insertedReferenceText = nil
            clearAutocomplete()
            return
        }
        guard composerFocused else { clearAutocomplete(); return }
        let text = draft.text as NSString
        let editor = NSApp.keyWindow?.firstResponder as? NSTextView
        let caret = min(editor?.selectedRange().location ?? text.length, text.length)
        let prefix = text.substring(to: caret)
        guard let range = prefix.range(of: #"(?<!\S)@[^\s"]*$"#, options: .regularExpression) else {
            clearAutocomplete()
            return
        }
        referenceRange = NSRange(range, in: prefix)
        referenceQuery = String(prefix[range].dropFirst())
        referenceSelection = 0
    }

    private func clearAutocomplete() {
        referenceRange = nil
        referenceQuery = ""
        referenceSelection = 0
    }

    private func moveReferenceSelection(_ direction: Int) -> KeyPress.Result {
        guard referenceRange != nil, !matchingFiles.isEmpty else { return .ignored }
        referenceSelection = max(0, min(matchingFiles.count - 1, referenceSelection + direction))
        return .handled
    }

    private func insertReference(_ path: String) {
        guard let range = referenceRange else { return }
        let text = draft.text as NSString
        guard NSMaxRange(range) <= text.length else { clearAutocomplete(); return }
        let reference = path.contains(where: \.isWhitespace) ? "@\"\(path)\"" : "@\(path)"
        let replacement = reference + " "
        let updated = text.replacingCharacters(in: range, with: replacement)
        insertedReferenceText = updated
        draft.text = updated
        clearAutocomplete()
        composerFocused = true
        let caret = NSRange(location: range.location + replacement.utf16.count, length: 0)
        DispatchQueue.main.async {
            guard draft.text == updated, let editor = NSApp.keyWindow?.firstResponder as? NSTextView else { return }
            editor.setSelectedRange(caret)
        }
    }

    private func acceptReferenceOrSend() {
        if referenceRange != nil, matchingFiles.indices.contains(referenceSelection) {
            insertReference(matchingFiles[referenceSelection])
        } else {
            send()
        }
    }

    private func referencedFiles(in text: String) -> [String] {
        let files = Set(workspace.project?.files ?? [])
        let pattern = #"(?<!\S)@(?:"([^"\n]+)"|([^\s]+))"#
        guard let regex = try? NSRegularExpression(pattern: pattern) else { return [] }
        let source = text as NSString
        var seen = Set<String>()
        return regex.matches(in: text, range: NSRange(location: 0, length: source.length)).compactMap { match in
            let range = match.range(at: 1).location == NSNotFound ? match.range(at: 2) : match.range(at: 1)
            let path = source.substring(with: range)
            return files.contains(path) && seen.insert(path).inserted ? path : nil
        }
    }

    private func send() {
        guard canSend else { return }
        let sent = draft
        clearAutocomplete()
        Task {
            if await workspace.sendSupervisor(id: sent.id, message: sent.text, agent: agentID, attachments: sent.attachments),
               draft.id == sent.id {
                draft = SupervisorDraft()
                attachmentError = nil
                composerFocused = true
            }
        }
    }
}
