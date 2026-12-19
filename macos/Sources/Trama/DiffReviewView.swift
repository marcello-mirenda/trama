import AppKit
import SwiftUI

struct ReviewPatchView: View {
    let patch: String
    let drafts: Set<DiffLocation>
    let minimumWidth: CGFloat
    let comment: (DiffLocation) -> Void
    @State private var lines: [ReviewDiffLine]?

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Text("Base").frame(width: 48, alignment: .trailing)
                Text("Proposed").frame(width: 56, alignment: .trailing)
                Spacer()
                Button("Copy diff", systemImage: "doc.on.doc") {
                    NSPasteboard.general.clearContents()
                    NSPasteboard.general.setString(patch, forType: .string)
                }
                .buttonStyle(.borderless)
            }
            .font(TramaTheme.font)
            .foregroundStyle(TramaTheme.muted)
            .padding(.horizontal, 12)
            .padding(.vertical, 7)
            .background(TramaTheme.sidebar)
            TramaDivider()

            if let lines {
                ScrollView([.horizontal, .vertical]) {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        ForEach(lines) { line in
                            row(line)
                        }
                    }
                    .padding(12)
                    .frame(minWidth: minimumWidth, alignment: .leading)
                }
            } else {
                ProgressView("Loading lines…")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        }
        .task(id: patch) {
            lines = nil
            let parsed = await Task.detached(priority: .userInitiated) { ReviewDiffLine.parse(patch) }.value
            if !Task.isCancelled { lines = parsed }
        }
    }

    private func row(_ line: ReviewDiffLine) -> some View {
        HStack(spacing: 10) {
            Text(line.base.map(String.init) ?? "")
                .frame(width: 48, alignment: .trailing)
                .accessibilityHidden(true)
            Text(line.proposed.map(String.init) ?? "")
                .frame(width: 56, alignment: .trailing)
                .accessibilityHidden(true)
            if let location = line.location {
                let hasDraft = drafts.contains(location)
                let label = hasDraft ? "Edit comment on \(location.label)" : "Add comment on \(location.label)"
                Button { comment(location) } label: {
                    Image(systemName: hasDraft ? "bubble.left.fill" : "plus.bubble")
                        .frame(width: 20)
                }
                .buttonStyle(.borderless)
                .foregroundStyle(hasDraft ? TramaTheme.accent : TramaTheme.muted)
                .accessibilityLabel(label)
                .help(label)
            } else {
                Color.clear.frame(width: 20, height: 1)
                    .accessibilityHidden(true)
            }
            Text(verbatim: line.text)
                .foregroundStyle(ink(for: line.kind))
                .textSelection(.enabled)
                .fixedSize(horizontal: true, vertical: false)
        }
        .font(TramaTheme.font)
        .foregroundStyle(TramaTheme.muted)
        .frame(minHeight: 18, alignment: .leading)
    }

    private func ink(for kind: ReviewDiffLine.Kind) -> Color {
        switch kind {
        case .header: TramaTheme.accent
        case .addition: TramaTheme.success
        case .removal: TramaTheme.failure
        case .context, .metadata: TramaTheme.text
        }
    }
}

struct ReviewCommentsView: View {
    let comments: [ReviewComment]
    let revision: String?
    let edit: (ReviewComment) -> Void
    let remove: (ReviewComment) -> Void
    let toggleResolution: (ReviewComment) -> Void

    var body: some View {
        if comments.isEmpty {
            ContentUnavailableView(
                "No review comments",
                systemImage: "bubble.left",
                description: Text("Use the comment button next to a line or block in Diff.")
            )
        } else {
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 10) {
                    ForEach(comments) { comment in
                        card(comment)
                    }
                }
            }
        }
    }

    private func card(_ comment: ReviewComment) -> some View {
        let current = comment.revision == revision
        return VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline) {
                Text(verbatim: comment.reference)
                    .font(TramaTheme.emphasis)
                    .textSelection(.enabled)
                Spacer()
                switch comment.status {
                case .draft:
                    Text(current ? "Draft" : "Draft on older diff")
                        .foregroundStyle(current ? TramaTheme.muted : TramaTheme.warning)
                case .sent:
                    Text("Sent").foregroundStyle(TramaTheme.muted)
                case .resolved:
                    Label("Resolved", systemImage: "checkmark.circle").foregroundStyle(TramaTheme.success)
                }
            }
            Text(verbatim: comment.text)
                .textSelection(.enabled)
            HStack {
                Text("Revision \(comment.revision.prefix(8))")
                    .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                Spacer()
                if comment.status == .draft {
                    if current { Button("Edit") { edit(comment) } }
                    Button("Remove", role: .destructive) { remove(comment) }
                } else {
                    Button(comment.status == .resolved ? "Reopen" : "Mark resolved") { toggleResolution(comment) }
                }
            }
            .buttonStyle(TramaButtonStyle.secondary)
        }
        .projectCard()
    }
}

struct ReviewCommentEditor: View {
    @Environment(\.dismiss) private var dismiss
    @FocusState private var focused: Bool
    @State var draft: ReviewComment
    @State private var saving = false
    @State private var error: String?
    let save: (ReviewComment) async throws -> Void

    private var trimmed: String { draft.text.trimmingCharacters(in: .whitespacesAndNewlines) }
    private var fits: Bool {
        ReviewComment.feedback(general: "", drafts: [draft]).utf8.count <= ReviewComment.maxFeedbackBytes
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(verbatim: draft.reference)
                .font(TramaTheme.emphasis)
                .textSelection(.enabled)
            TextField("What should change here?", text: $draft.text, axis: .vertical)
                .textFieldStyle(.roundedBorder)
                .lineLimit(3...8)
                .focused($focused)
                .accessibilityLabel("Review comment")
                .disabled(saving)
            if !fits {
                Text("Shorten the comment to fit the 4,096-byte feedback limit.")
                    .foregroundStyle(TramaTheme.warning)
            }
            if let error {
                Label(error, systemImage: "exclamationmark.triangle")
                    .foregroundStyle(TramaTheme.failure)
            }
            HStack {
                Spacer()
                Button("Cancel") { dismiss() }
                    .keyboardShortcut(.cancelAction)
                    .disabled(saving)
                Button(saving ? "Saving…" : "Save draft") {
                    draft.text = trimmed
                    saving = true
                    error = nil
                    Task {
                        defer { saving = false }
                        do {
                            try await save(draft)
                            dismiss()
                        } catch {
                            self.error = error.localizedDescription
                        }
                    }
                }
                .disabled(saving || trimmed.isEmpty || !fits)
                .keyboardShortcut(.defaultAction)
            }
        }
        .padding(20)
        .frame(width: 460)
        .interactiveDismissDisabled(saving)
        .onAppear { focused = true }
    }
}
