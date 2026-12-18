import AppKit
import SwiftUI
import UniformTypeIdentifiers

struct TaskResultView: View {
    let task: GoalInfo
    var followUps: [GoalInfo] = []
    var createFollowUps: (([Int]) -> Void)?
    var openTask: ((String) -> Void)?
    @State private var showsMarkdown = false
    @State private var exportError: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            if let error = task.resultError {
                Label(error, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(TramaTheme.warning)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if let result = task.result {
                VStack(alignment: .leading, spacing: 12) {
                    ViewThatFits(in: .horizontal) {
                        HStack {
                            resultHeading
                            Spacer()
                            resultActions(result)
                        }
                        VStack(alignment: .leading, spacing: 8) {
                            resultHeading
                            resultActions(result)
                        }
                    }
                    if let exportError {
                        Text(exportError).foregroundStyle(TramaTheme.failure)
                    }
                    if let path = task.documentPath {
                        Button("Show document in Finder", systemImage: "folder") {
                            NSWorkspace.shared.activateFileViewerSelecting([URL(fileURLWithPath: path)])
                        }
                        .buttonStyle(.borderless)
                        .font(TramaTheme.font)
                    }
                    if task.documentModified == true {
                        Label("The Markdown file has been edited since approval. This view shows the approved report.", systemImage: "pencil")
                            .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                    }
                    TramaDivider()
                    if showsMarkdown {
                        Text(verbatim: result.exportMarkdown)
                            .font(TramaTheme.font)
                            .textSelection(.enabled)
                    } else {
                        MarkdownReport(markdown: result.markdown, showsTitle: true)
                    }
                }
                .projectCard()
                if task.taskKind == .analysis, task.state == .accepted {
                    followUpAction(number: 0, label: "Create planning task")
                }
                if task.taskKind == .review || task.taskKind == .planning {
                    VStack(alignment: .leading, spacing: 12) {
                        HStack {
                            Text(task.taskKind == .review ? "Findings" : "Proposed tasks")
                                .font(TramaTheme.emphasis)
                            Spacer()
                            if task.taskKind == .planning, task.state == .accepted, let createFollowUps,
                               result.items.indices.contains(where: { existingTask(number: $0 + 1) == nil }) {
                                Button("Create all tasks", systemImage: "plus.rectangle.on.rectangle") { createFollowUps([]) }
                                    .buttonStyle(TramaButtonStyle.primary)
                            }
                        }
                        if !result.items.isEmpty {
                            ForEach(result.items.indices, id: \.self) { index in
                                if index > 0 { TramaDivider() }
                                itemCard(result.items[index], index: index)
                            }
                        } else {
                            Text(task.taskKind == .review ? "No actionable findings." : "No follow-up tasks proposed.")
                                .foregroundStyle(TramaTheme.muted)
                        }
                    }
                    .projectCard()
                }
            } else if task.resultError == nil {
                ContentUnavailableView("No result available", systemImage: task.taskKind.icon)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var resultHeading: some View {
        Label(task.taskKind.label + " result", systemImage: task.taskKind.icon)
            .font(TramaTheme.emphasis)
            .fixedSize(horizontal: true, vertical: false)
    }

    private func resultActions(_ result: TaskResult) -> some View {
        HStack {
            Button(showsMarkdown ? "Show report" : "Show Markdown") { showsMarkdown.toggle() }
                .buttonStyle(TramaButtonStyle.secondary)
            Button("Export Markdown", systemImage: "square.and.arrow.up") { export(result) }
                .buttonStyle(TramaButtonStyle.secondary)
        }
    }

    private func itemCard(_ item: ResultItem, index: Int) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline) {
                Text(task.taskKind == .planning ? "\(index + 1). \(item.title)" : item.title)
                    .font(TramaTheme.emphasis)
                Spacer(minLength: 8)
                if let severity = item.severity {
                    Text(severity.capitalized)
                        .foregroundStyle(severity == "critical" || severity == "high" ? TramaTheme.failure : TramaTheme.muted)
                }
            }
            if let reference = item.reference {
                Label(reference, systemImage: "doc.text")
                    .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                    .textSelection(.enabled)
            }
            MarkdownReport(markdown: item.objective, showsTitle: true)
            if let dependencies = item.dependsOn, !dependencies.isEmpty {
                Label("Requires \(dependencies.map(String.init).joined(separator: ", "))", systemImage: "link")
                    .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
            }
            HStack {
                Label(item.kind.label, systemImage: item.kind.icon)
                    .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                Spacer()
                if task.state == .accepted {
                    followUpAction(number: index + 1, label: item.dependsOn?.isEmpty == false ? "Create with prerequisites" : "Create task")
                }
            }
        }
    }

    private func existingTask(number: Int) -> GoalInfo? {
        followUps.first { $0.sourceTaskId == task.id && $0.sourceItem == number }
    }

    @ViewBuilder private func followUpAction(number: Int, label: String) -> some View {
        if let existing = existingTask(number: number) {
            if let openTask {
                Button("\(existing.statusLabel) · Open task", systemImage: existing.statusIcon) { openTask(existing.id) }
                    .buttonStyle(TramaButtonStyle.secondary)
            } else {
                Label(existing.statusLabel, systemImage: existing.statusIcon).foregroundStyle(TramaTheme.muted)
            }
        } else if let createFollowUps {
            Button(label, systemImage: "plus") { createFollowUps([number]) }
                .buttonStyle(TramaButtonStyle.secondary)
        }
    }

    private func export(_ result: TaskResult) {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = "\(task.taskKind.rawValue)-\(task.id.prefix(8)).md"
        panel.allowedContentTypes = [UTType(filenameExtension: "md") ?? .plainText]
        guard panel.runModal() == .OK, let url = panel.url else { return }
        do {
            try result.exportMarkdown.write(to: url, atomically: true, encoding: .utf8)
            exportError = nil
        } catch {
            exportError = error.localizedDescription
        }
    }
}
