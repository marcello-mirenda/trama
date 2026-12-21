import SwiftUI

struct DiffReviewActions {
    let drafts: [ReviewComment]
    let comment: (String, DiffLocation) -> Void
}

struct DiffFilesView: View {
    enum Layout {
        case columns, inline
    }

    let files: [ChangedFile]
    var layout: Layout = .columns
    var review: DiffReviewActions?
    @State private var selectedPath: String?

    var body: some View {
        Group {
            if layout == .inline {
                inline
            } else {
                columns
            }
        }
        .onChange(of: files.map(\.path), initial: true) {
            if !files.contains(where: { $0.path == selectedPath }) { selectedPath = files.first?.path }
        }
    }

    private var columns: some View {
        HSplitView {
            List(files, selection: $selectedPath) { file in
                VStack(alignment: .leading, spacing: 3) {
                    Text(file.path).lineLimit(1).truncationMode(.middle).help(file.path)
                    Text(file.statusLabel).font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                }
                .tag(file.path)
            }
            .accessibilityLabel("Changed files")
            .frame(minWidth: 155, idealWidth: 185, maxWidth: 245)

            patch.frame(minWidth: 290, maxWidth: .infinity, maxHeight: .infinity)
        }
        .frame(minHeight: 200)
        .background(TramaTheme.panel)
        .overlay { RoundedRectangle(cornerRadius: 6).strokeBorder(TramaTheme.border) }
    }

    private var inline: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Text(files.count == 1 ? "1 file changed" : "\(files.count) files changed")
                    .font(TramaTheme.emphasis)
                    .foregroundStyle(TramaTheme.muted)
                    .fixedSize()
                if files.count == 1, let file = files.first {
                    Text(file.path)
                        .font(TramaTheme.font).lineLimit(1).truncationMode(.middle).help(file.path)
                    Spacer(minLength: 0)
                    Text(file.statusLabel).font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                } else {
                    Picker("Changed file", selection: $selectedPath) {
                        ForEach(files) { file in
                            Text("\(file.path) · \(file.statusLabel)").tag(Optional(file.path))
                        }
                    }
                    .labelsHidden()
                    .pickerStyle(.menu)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .help(selectedPath ?? "Changed file")
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(TramaTheme.sidebar)
            TramaDivider()
            patch
        }
    }

    @ViewBuilder private var patch: some View {
        if let file = files.first(where: { $0.path == selectedPath }) ?? files.first {
            GeometryReader { viewport in
                if let review {
                    ReviewPatchView(
                        patch: file.patch,
                        drafts: Set(review.drafts.filter { $0.path == file.path }.map(\.location)),
                        minimumWidth: viewport.size.width,
                        comment: { review.comment(file.path, $0) }
                    )
                } else {
                    ScrollView([.horizontal, .vertical]) {
                        DiffPatchText(patch: file.patch)
                            .font(TramaTheme.mono)
                            .textSelection(.enabled)
                            .fixedSize(horizontal: true, vertical: true)
                            .padding(12)
                            .frame(minWidth: viewport.size.width, minHeight: viewport.size.height, alignment: .topLeading)
                    }
                }
            }
            .accessibilityLabel("Diff for \(file.path)")
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .background(TramaTheme.editor)
            .id(file.path)
        } else {
            ContentUnavailableView("No files changed", systemImage: "doc.text")
        }
    }
}

private struct DiffPatchText: View {
    let patch: String
    @State private var highlighted: AttributedString?

    var body: some View {
        Group {
            if let highlighted { Text(highlighted) }
            else { Text(verbatim: patch) }
        }
        .task(id: patch) {
            highlighted = nil
            let result = await Task.detached(priority: .userInitiated) { Self.highlight(patch) }.value
            if !Task.isCancelled { highlighted = result }
        }
    }

    private nonisolated static func highlight(_ patch: String) -> AttributedString? {
        let colored = NSMutableAttributedString(string: patch)
        var inHunk = false
        patch.enumerateSubstrings(in: patch.startIndex..<patch.endIndex, options: .byLines) { line, range, _, _ in
            guard let line else { return }
            let color: NSColor?
            if line.hasPrefix("@@") {
                inHunk = true
                color = TramaTheme.accentInk
            } else if inHunk && line.hasPrefix("+") {
                color = TramaTheme.additionInk
            } else if inHunk && line.hasPrefix("-") {
                color = TramaTheme.removalInk
            } else {
                color = nil
            }
            if let color { colored.addAttribute(.foregroundColor, value: color, range: NSRange(range, in: patch)) }
        }
        return try? AttributedString(colored, including: \.appKit)
    }
}
