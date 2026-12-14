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
                        .foregroundStyle(TramaTheme.warning)
                }
                if let active {
                    Button { openTask(active.id) } label: {
                        HStack(spacing: 12) {
                            Image(systemName: "doc.text.magnifyingglass").foregroundStyle(TramaTheme.accent)
                            VStack(alignment: .leading, spacing: 4) {
                                Text("Task \(active.state.label.lowercased())").font(.caption.weight(.semibold)).foregroundStyle(TramaTheme.muted)
                                Text(active.prompt).font(.headline).lineLimit(2)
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
        let shape = RoundedRectangle(cornerRadius: 16)
        return VStack(alignment: .leading, spacing: 16) {
            HStack(spacing: 14) {
                Image(systemName: "folder")
                    .font(.system(size: 23, weight: .medium))
                    .foregroundStyle(TramaTheme.accent)
                    .frame(width: 50, height: 50)
                    .background(TramaTheme.selection, in: RoundedRectangle(cornerRadius: 12))
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 4) {
                    Text(URL(fileURLWithPath: project.root).lastPathComponent)
                        .font(.system(size: 32, weight: .semibold))
                        .lineLimit(2)
                    Text(project.root)
                        .font(.caption.monospaced())
                        .foregroundStyle(TramaTheme.muted)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .help(project.root)
                }
                Spacer(minLength: 6)
                Button(active == nil ? "New task" : "Open task", systemImage: active == nil ? "plus" : "arrow.up.right", action: goalAction)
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
                Label(project.dirty ? "Local changes" : "Clean worktree", systemImage: project.dirty ? "circle.lefthalf.filled" : "checkmark.circle")
                    .foregroundStyle(project.dirty ? TramaTheme.warning : TramaTheme.success)
                    .fixedSize()
            }
            .font(.callout.weight(.medium))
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
            HStack {
                Label {
                    Text("Project analysis").font(.headline)
                } icon: {
                    Image(systemName: "doc.text").foregroundStyle(TramaTheme.accent)
                }
                Spacer()
                if let report = project.analysis {
                    Button("Show Markdown", systemImage: "arrow.up.right.square") {
                        NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: report.path)])
                    }
                    .buttonStyle(TramaButtonStyle.secondary)
                    .help(report.path)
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

    private var recent: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("Recent tasks").font(.headline)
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
                        Text("•").foregroundStyle(TramaTheme.muted).accessibilityHidden(true)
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
