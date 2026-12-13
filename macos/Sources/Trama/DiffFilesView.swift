import SwiftUI

struct DiffFilesView: View {
    enum Layout {
        case columns, inline
    }

    let files: [ChangedFile]
    var layout: Layout = .columns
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
                    Text(file.statusLabel).font(.caption).foregroundStyle(.secondary)
                }
                .tag(file.path)
            }
            .accessibilityLabel("File modificati")
            .frame(minWidth: 155, idealWidth: 185, maxWidth: 245)

            patch.frame(minWidth: 290, maxWidth: .infinity, maxHeight: .infinity)
        }
        .frame(minHeight: 200)
        .overlay { RoundedRectangle(cornerRadius: 6).strokeBorder(.quaternary) }
    }

    private var inline: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Text(files.count == 1 ? "1 file modificato" : "\(files.count) file modificati")
                    .font(.caption.weight(.medium))
                    .foregroundStyle(.secondary)
                    .fixedSize()
                if files.count == 1, let file = files.first {
                    Text(file.path)
                        .font(.callout.monospaced()).lineLimit(1).truncationMode(.middle).help(file.path)
                    Spacer(minLength: 0)
                    Text(file.statusLabel).font(.caption).foregroundStyle(.secondary)
                } else {
                    Picker("File modificato", selection: $selectedPath) {
                        ForEach(files) { file in
                            Text("\(file.path) · \(file.statusLabel)").tag(Optional(file.path))
                        }
                    }
                    .labelsHidden()
                    .pickerStyle(.menu)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .help(selectedPath ?? "File modificato")
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color(nsColor: .controlBackgroundColor))
            Divider()
            patch
        }
    }

    @ViewBuilder private var patch: some View {
        if let file = files.first(where: { $0.path == selectedPath }) ?? files.first {
            GeometryReader { viewport in
                ScrollView([.horizontal, .vertical]) {
                    DiffPatchText(patch: file.patch)
                        .font(.system(.caption, design: .monospaced))
                        .textSelection(.enabled)
                        .fixedSize(horizontal: true, vertical: true)
                        .padding(12)
                        .frame(minWidth: viewport.size.width, minHeight: viewport.size.height, alignment: .topLeading)
                }
            }
            .accessibilityLabel("Diff di \(file.path)")
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .background(Color(nsColor: .textBackgroundColor))
            .id(file.path)
        } else {
            ContentUnavailableView("Nessun file modificato", systemImage: "doc.text")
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
                color = .systemTeal
            } else if inHunk && line.hasPrefix("+") {
                color = .systemGreen
            } else if inHunk && line.hasPrefix("-") {
                color = .systemRed
            } else {
                color = nil
            }
            if let color { colored.addAttribute(.foregroundColor, value: color, range: NSRange(range, in: patch)) }
        }
        return try? AttributedString(colored, including: \.appKit)
    }
}
