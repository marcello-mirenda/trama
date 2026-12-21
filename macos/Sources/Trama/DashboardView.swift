import AppKit
import SwiftUI

struct DashboardView: View {
    let project: ProjectSnapshot
    let tasks: [GoalInfo]
    let busy: Bool
    let regeneratingAnalysis: Bool
    let openTask: (String) -> Void
    let goalAction: () -> Void
    let regenerateAnalysis: () -> Void
    let openLocalChanges: () -> Void
    let configureVerification: () -> Void

    private var active: [GoalInfo] { tasks.filter { $0.state.isOpen } }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 22) {
                header
                if let commands = project.localCommands, !commands.isEmpty {
                    LocalCommandDetails(commands: commands)
                        .projectCard()
                }
                HStack {
                    VStack(alignment: .leading, spacing: 5) {
                        Text("Verification profile").font(TramaTheme.emphasis)
                        if let profile = project.verificationProfile {
                            Text("\(profile.checks.count) checks · \(profile.automatic ? "Automatic verification on" : "Automatic verification off")")
                                .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                        } else {
                            Text("Configure test, lint and build commands.").foregroundStyle(TramaTheme.muted)
                        }
                    }
                    Spacer()
                    Button("Configure", systemImage: "slider.horizontal.3", action: configureVerification)
                        .buttonStyle(TramaButtonStyle.secondary)
                        .disabled(busy)
                }
                .projectCard()
                ForEach(project.warnings ?? [], id: \.self) { warning in
                    Label(warning, systemImage: "exclamationmark.triangle")
                        .font(TramaTheme.font)
                        .foregroundStyle(TramaTheme.warning)
                }
                ForEach(active) { active in
                    Button { openTask(active.id) } label: {
                        HStack(spacing: 12) {
                            Image(systemName: active.statusIcon).foregroundStyle(TramaTheme.accent)
                            VStack(alignment: .leading, spacing: 4) {
                                Text("\(active.taskKind.label) · \(active.statusLabel)").font(TramaTheme.emphasis).foregroundStyle(TramaTheme.muted)
                                Text(active.prompt).font(TramaTheme.emphasis).lineLimit(2)
                            }
                            Spacer(minLength: 8)
                            Image(systemName: "chevron.right").foregroundStyle(TramaTheme.muted)
                        }
                        .projectCard()
                    }
                    .buttonStyle(.plain)
                }
                ViewThatFits(in: .horizontal) {
                    HStack(alignment: .top, spacing: 18) {
                        analysis.frame(minWidth: 355, maxWidth: .infinity)
                        recent.frame(width: 242)
                    }
                    VStack(alignment: .leading, spacing: 18) {
                        analysis
                        recent
                    }
                }
            }
            .padding(26)
            .frame(maxWidth: 1120, alignment: .leading)
            .frame(maxWidth: .infinity)
        }
        .background(TramaTheme.canvas)
    }

    private var header: some View {
        let shape = RoundedRectangle(cornerRadius: 6)
        return VStack(alignment: .leading, spacing: 16) {
            HStack(spacing: 14) {
                Image(systemName: "folder")
                    .font(.system(size: 23, weight: .medium))
                    .foregroundStyle(TramaTheme.accent)
                    .frame(width: 50, height: 50)
                    .background(TramaTheme.selection, in: RoundedRectangle(cornerRadius: 4))
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 4) {
                    Text(URL(fileURLWithPath: project.root).lastPathComponent)
                        .font(TramaTheme.emphasis)
                        .lineLimit(2)
                    Text(project.root)
                        .font(TramaTheme.font)
                        .foregroundStyle(TramaTheme.muted)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .help(project.root)
                }
                Spacer(minLength: 6)
                Button("New task", systemImage: "plus", action: goalAction)
                    .buttonStyle(TramaButtonStyle.primary)
                    .fixedSize()
                    .disabled(busy)
            }
            TramaDivider()
            HStack(spacing: 20) {
                Label(project.branch == "(detached)" ? "Detached HEAD" : project.branch, systemImage: "arrow.triangle.branch")
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .foregroundStyle(TramaTheme.accent)
                Button(action: openLocalChanges) {
                    Label(project.dirty ? "Local changes" : "Clean worktree",
                          systemImage: project.dirty ? "circle.lefthalf.filled" : "checkmark.circle")
                        .foregroundStyle(project.dirty ? TramaTheme.warning : TramaTheme.success)
                }
                .buttonStyle(TramaButtonStyle.secondary)
                .help("Manage local changes and saved stashes")
                .fixedSize()
                .disabled(busy)
            }
            .font(TramaTheme.emphasis)
        }
        .padding(20)
        .background(
            LinearGradient(colors: [TramaTheme.raised, TramaTheme.panel], startPoint: .topTrailing, endPoint: .bottomLeading),
            in: shape
        )
        .overlay { shape.strokeBorder(TramaTheme.border) }
    }

    private var analysis: some View {
        VStack(alignment: .leading, spacing: 14) {
            ViewThatFits(in: .horizontal) {
                HStack {
                    analysisTitle.fixedSize()
                    Spacer(minLength: 12)
                    analysisActions
                }
                VStack(alignment: .leading, spacing: 10) {
                    analysisTitle
                    analysisActions
                }
            }
            TramaDivider()
            if let report = project.analysis {
                MarkdownReport(markdown: report.markdown)
            } else {
                Text("Analysis unavailable").foregroundStyle(TramaTheme.muted)
            }
        }
        .projectCard()
    }

    private var analysisTitle: some View {
        Label {
            Text("Project analysis").font(TramaTheme.emphasis)
        } icon: {
            Image(systemName: "doc.text").foregroundStyle(TramaTheme.accent)
        }
        .accessibilityAddTraits(.isHeader)
    }

    private var analysisActions: some View {
        HStack(spacing: 8) {
            if let report = project.analysis {
                Button("Show Markdown", systemImage: "arrow.up.right.square") {
                    NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: report.path)])
                }
                .help(report.path)
            }
            Button(action: regenerateAnalysis) {
                Label {
                    Text(regeneratingAnalysis ? "Regenerating…" : "Regenerate")
                } icon: {
                    if regeneratingAnalysis {
                        ProgressView().controlSize(.small)
                    } else {
                        Image(systemName: "arrow.clockwise")
                    }
                }
            }
            .disabled(busy)
            .help("Replace the saved Markdown with a new analysis of the current worktree.")
        }
        .buttonStyle(TramaButtonStyle.secondary)
        .fixedSize()
    }

    private var recent: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Recent tasks").font(TramaTheme.emphasis)
            if tasks.isEmpty {
                Text("Tasks will appear here after you start them.").foregroundStyle(TramaTheme.muted)
            } else {
                ForEach(Array(tasks.prefix(4))) { task in
                    TramaDivider()
                    Button { openTask(task.id) } label: { TaskRow(task: task) }
                        .buttonStyle(.plain)
                }
            }
        }
        .projectCard()
    }
}

struct LocalCommandDetails: View {
    let commands: LocalCommands

    var body: some View {
        VStack(alignment: .leading, spacing: 9) {
            Label("Run and test locally", systemImage: "terminal")
                .font(TramaTheme.emphasis)
            command("Setup", commands.setupCommand)
            command("Run", commands.runCommand)
            command("Open", commands.runURL)
            command("Tests", commands.testCommand)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder private func command(_ label: String, _ value: String?) -> some View {
        if let value {
            VStack(alignment: .leading, spacing: 3) {
                Text(label).foregroundStyle(TramaTheme.muted)
                Text(verbatim: value).font(TramaTheme.mono).textSelection(.enabled)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}

struct MarkdownReport: View {
    let markdown: String
    var showsTitle = false

    private enum Block {
        case line(String)
        case code(String)
        case table([[String]])
    }

    var body: some View {
        let rows = blocks
        VStack(alignment: .leading, spacing: 8) {
            ForEach(rows.indices, id: \.self) { index in
                switch rows[index] {
                case .line(let raw):
                    renderLine(raw, first: index == 0)
                case .code(let code):
                    ScrollView(.horizontal) {
                        Text(verbatim: code).font(TramaTheme.mono)
                            .fixedSize(horizontal: true, vertical: false)
                            .padding(10)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .background(TramaTheme.editor, in: RoundedRectangle(cornerRadius: 5))
                    .overlay { RoundedRectangle(cornerRadius: 5).strokeBorder(TramaTheme.border) }
                case .table(let cells):
                    ScrollView(.horizontal) {
                        Grid(alignment: .leading, horizontalSpacing: 14, verticalSpacing: 9) {
                            ForEach(cells.indices, id: \.self) { row in
                                GridRow {
                                    ForEach(cells[row].indices, id: \.self) { column in
                                        inline(cells[row][column])
                                            .fontWeight(row == 0 ? .semibold : .regular)
                                            .fixedSize(horizontal: true, vertical: false)
                                    }
                                }
                                if row == 0 { TramaDivider() }
                            }
                        }
                        .padding(10)
                    }
                    .background(TramaTheme.editor, in: RoundedRectangle(cornerRadius: 5))
                }
            }
        }
        .textSelection(.enabled)
    }

    @ViewBuilder private func renderLine(_ raw: String, first: Bool) -> some View {
        let line = raw.trimmingCharacters(in: .whitespaces)
        if line.hasPrefix("# ") {
            inline(String(line.dropFirst(2))).font(.title2).accessibilityAddTraits(.isHeader)
        } else if line.hasPrefix("## ") {
            if !first { TramaDivider().padding(.vertical, 4) }
            inline(String(line.dropFirst(3))).font(.headline).accessibilityAddTraits(.isHeader)
        } else if line.hasPrefix("### ") {
            inline(String(line.dropFirst(4))).font(.subheadline.weight(.semibold)).accessibilityAddTraits(.isHeader)
        } else if line.hasPrefix("- ") || line.hasPrefix("* ") || line.hasPrefix("+ ") {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text("•").foregroundStyle(TramaTheme.muted).accessibilityHidden(true)
                inline(String(line.dropFirst(2)))
            }
            .padding(.leading, raw.first?.isWhitespace == true ? 15 : 0)
        } else if let marker = line.range(of: #"^\d+\.\s"#, options: .regularExpression) {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(line[marker]).foregroundStyle(TramaTheme.muted)
                inline(String(line[marker.upperBound...]))
            }
            .padding(.leading, raw.first?.isWhitespace == true ? 15 : 0)
        } else if line.hasPrefix("> ") {
            HStack(alignment: .top, spacing: 8) {
                Rectangle().fill(TramaTheme.accent).frame(width: 2)
                inline(String(line.dropFirst(2))).foregroundStyle(TramaTheme.muted)
            }
            .fixedSize(horizontal: false, vertical: true)
        } else if ["---", "***", "___"].contains(line) {
            TramaDivider()
        } else {
            inline(line)
        }
    }

    private var blocks: [Block] {
        let lines = markdown.replacingOccurrences(of: "\r\n", with: "\n").components(separatedBy: .newlines)
        var result: [Block] = []
        var index = 0
        while index < lines.count {
            let raw = lines[index]
            let line = raw.trimmingCharacters(in: .whitespaces)
            index += 1
            if line.hasPrefix("```") || line.hasPrefix("~~~") {
                let fence = String(line.prefix(while: { $0 == line.first }))
                var code: [String] = []
                while index < lines.count {
                    let next = lines[index]
                    index += 1
                    if next.trimmingCharacters(in: .whitespaces).hasPrefix(fence) { break }
                    code.append(next)
                }
                result.append(.code(code.joined(separator: "\n")))
            } else if line.contains("|"), index < lines.count, isTableSeparator(lines[index]),
                      tableCells(line).count == tableCells(lines[index]).count {
                var cells = [tableCells(raw)]
                index += 1
                while index < lines.count, lines[index].contains("|") {
                    cells.append(tableCells(lines[index]))
                    index += 1
                }
                result.append(.table(cells))
            } else if !line.isEmpty && (showsTitle || !line.hasPrefix("# ")) {
                result.append(.line(raw))
            }
        }
        return result
    }

    private func tableCells(_ line: String) -> [String] {
        var row = line.trimmingCharacters(in: .whitespaces)
        if row.hasPrefix("|") { row.removeFirst() }
        if row.hasSuffix("|") { row.removeLast() }
        return row.components(separatedBy: "|").map { $0.trimmingCharacters(in: .whitespaces) }
    }

    private func isTableSeparator(_ line: String) -> Bool {
        let cells = tableCells(line)
        return !cells.isEmpty && cells.allSatisfy {
            $0.range(of: #"^:?-{3,}:?$"#, options: .regularExpression) != nil
        }
    }

    private func inline(_ text: String) -> Text {
        var value = (try? AttributedString(markdown: text, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace)))
            ?? AttributedString(text)
        let codeRanges = value.runs.filter { $0.inlinePresentationIntent?.contains(.code) == true }.map(\.range)
        for range in codeRanges { value[range].font = TramaTheme.mono }
        return Text(value)
    }
}
