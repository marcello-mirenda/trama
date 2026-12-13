import SwiftUI

struct DiffFilesView: View {
    let files: [ChangedFile]
    @State private var selectedPath: String?

    var body: some View {
        HSplitView {
            List(files, selection: $selectedPath) { file in
                VStack(alignment: .leading, spacing: 3) {
                    Text(file.path).lineLimit(1).truncationMode(.middle).help(file.path)
                    Text(file.statusLabel)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                .tag(file.path)
            }
            .accessibilityLabel("File modificati")
            .frame(minWidth: 155, idealWidth: 185, maxWidth: 245)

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
        .onChange(of: files.map(\.path), initial: true) {
            if !files.contains(where: { $0.path == selectedPath }) { selectedPath = files.first?.path }
        }
    }
}
