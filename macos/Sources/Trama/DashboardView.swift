import AppKit
import SwiftUI

struct DashboardView: View {
    let project: ProjectSnapshot
    let tasks: [GoalInfo]
    let busy: Bool
    let openTask: (String) -> Void
    let goalAction: () -> Void

    private var active: GoalInfo? { tasks.first { $0.state.isOpen } }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 22) {
                header
                ForEach(project.warnings ?? [], id: \.self) { warning in
                    Label(warning, systemImage: "exclamationmark.triangle")
                        .font(.callout)
                        .foregroundStyle(.secondary)
                }
                if let active {
                    Button { openTask(active.id) } label: {
                        HStack(spacing: 12) {
                            Image(systemName: "doc.text.magnifyingglass").foregroundStyle(Color.accentColor)
                            VStack(alignment: .leading, spacing: 4) {
                                Text("Task \(active.state.label.lowercased())").font(.caption.weight(.semibold)).foregroundStyle(.secondary)
                                Text(active.prompt).font(.headline).lineLimit(2)
                            }
                            Spacer(minLength: 8)
                            Image(systemName: "chevron.right").foregroundStyle(.secondary)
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
        .background(Color(nsColor: .windowBackgroundColor))
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .firstTextBaseline, spacing: 12) {
                Text(URL(fileURLWithPath: project.root).lastPathComponent)
                    .font(.system(size: 30, weight: .semibold)).lineLimit(2)
                Spacer(minLength: 6)
                Button(active == nil ? "Nuovo task" : "Apri task", systemImage: active == nil ? "plus" : "arrow.up.right", action: goalAction)
                    .buttonStyle(.borderedProminent)
                    .fixedSize()
                    .disabled(busy)
            }
            HStack(spacing: 16) {
                Label(project.branch == "(detached)" ? "HEAD staccato" : project.branch, systemImage: "arrow.triangle.branch")
                Label(project.dirty ? "Con modifiche" : "Copia pulita", systemImage: project.dirty ? "circle.lefthalf.filled" : "checkmark.circle")
            }
            .font(.callout)
            .foregroundStyle(.secondary)
            Text(project.root)
                .font(.caption)
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .truncationMode(.middle)
                .help(project.root)
        }
    }

    private var analysis: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Label("Analisi del progetto", systemImage: "doc.text").font(.headline)
                Spacer()
                if let report = project.analysis {
                    Button("Mostra Markdown", systemImage: "arrow.up.right.square") {
                        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: report.path)])
                    }
                    .help(report.path)
                }
            }
            Divider()
            if let report = project.analysis {
                MarkdownReport(markdown: report.markdown)
            } else {
                Text("Analisi non disponibile").foregroundStyle(.secondary)
            }
        }
        .projectCard()
    }

    private var recent: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Task recenti").font(.headline)
            if tasks.isEmpty {
                Text("I tuoi task compariranno qui dopo l’avvio.").foregroundStyle(.secondary)
            } else {
                ForEach(Array(tasks.prefix(4))) { task in
                    Divider()
                    Button { openTask(task.id) } label: { TaskRow(task: task) }
                        .buttonStyle(.plain)
                }
            }
        }
        .projectCard()
    }
}

private struct MarkdownReport: View {
    let markdown: String

    var body: some View {
        let rows = lines
        VStack(alignment: .leading, spacing: 8) {
            ForEach(rows.indices, id: \.self) { index in
                let line = rows[index]
                if line.hasPrefix("## ") {
                    Text(line.dropFirst(3)).font(.headline).padding(.top, index == 0 ? 0 : 7)
                } else if line.hasPrefix("- ") {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text("•").foregroundStyle(.secondary).accessibilityHidden(true)
                        inline(String(line.dropFirst(2)))
                    }
                } else {
                    inline(line)
                }
            }
        }
        .textSelection(.enabled)
    }

    private var lines: [String] {
        markdown.split(whereSeparator: \.isNewline)
            .map { $0.trimmingCharacters(in: .whitespaces) }
            .filter { !$0.isEmpty && !$0.hasPrefix("# ") }
    }

    private func inline(_ text: String) -> Text {
        let value = try? AttributedString(markdown: text, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace))
        return Text(value ?? AttributedString(text))
    }
}

extension View {
    func projectCard() -> some View {
        padding(16)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color(nsColor: .controlBackgroundColor), in: RoundedRectangle(cornerRadius: 12))
            .overlay { RoundedRectangle(cornerRadius: 12).strokeBorder(.quaternary) }
    }
}
