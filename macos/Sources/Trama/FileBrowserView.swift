import SwiftUI

struct FileBrowserView: View {
    @ObservedObject var workspace: Workspace
    @State private var expandedFolders: Set<String> = []

    @State private var showsHistory = true

    var body: some View {
        HSplitView {
            browser.frame(minWidth: 160, idealWidth: 210, maxWidth: 265, maxHeight: .infinity)
            VStack(spacing: 0) {
                Group {
                    if let path = workspace.openPath {
                        editor(path: path)
                    } else {
                        ContentUnavailableView("Seleziona un file", systemImage: "doc.text")
                    }
                }
                .frame(minWidth: 305, maxWidth: .infinity, maxHeight: .infinity)
                .background(Color(nsColor: .textBackgroundColor))
                Divider()
                history
            }
        }
        .onChange(of: workspace.openPath, initial: true) { expandSelectedFile() }
    }

    private var history: some View {
        DisclosureGroup("Cronologia Git", isExpanded: $showsHistory) {
            if let commits = workspace.project?.commits {
                if commits.isEmpty {
                    Text("Nessun commit").foregroundStyle(.secondary)
                } else {
                    List(commits, id: \.hash) { commit in
                        VStack(alignment: .leading, spacing: 3) {
                            Text(verbatim: commit.subject)
                                .lineLimit(1)
                                .help(commit.subject)
                            HStack {
                                Text(String(commit.hash.prefix(8))).monospaced().help(commit.hash)
                                Text(verbatim: commit.author).lineLimit(1)
                                Spacer()
                                if let date = try? Date(commit.date, strategy: .iso8601) {
                                    Text(date, format: .dateTime.day().month().year().hour().minute())
                                }
                            }
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        }
                        .textSelection(.enabled)
                    }
                    .listStyle(.plain)
                    .frame(height: 155)
                }
            } else {
                Text("Cronologia non disponibile").foregroundStyle(.secondary)
            }
        }
        .padding(10)
    }

    private var browser: some View {
        VStack(spacing: 0) {
            HStack {
                Label("File del progetto", systemImage: "folder")
                    .font(.callout.weight(.semibold))
                    .lineLimit(1)
                Spacer(minLength: 4)
                if let count = workspace.project?.files.count, count > 0 {
                    Text(count.formatted())
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                        .accessibilityLabel("\(count) file")
                }
            }
            .padding(.horizontal, 12)
            .frame(height: 52)
            Divider()

            if workspace.files.isEmpty {
                ContentUnavailableView("Nessun file", systemImage: "doc")
            } else {
                List {
                    ForEach(workspace.files) { node in
                        FileTreeItem(node: node, openPath: workspace.openPath, busy: workspace.busy, expanded: $expandedFolders) { path in
                            if path != workspace.openPath { workspace.request(.openFile(path)) }
                        }
                    }
                }
                .listStyle(.plain)
                .scrollContentBackground(.hidden)
                .accessibilityLabel("Albero dei file")
            }
        }
        .background(Color(nsColor: .controlBackgroundColor))
    }

    private func editor(path: String) -> some View {
        let name = path.split(separator: "/").last.map(String.init) ?? path
        let folder = path.lastIndex(of: "/").map { String(path[..<$0]) }

        return VStack(spacing: 0) {
            HStack(spacing: 10) {
                Image(systemName: "doc.text")
                    .foregroundStyle(Color.accentColor)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 3) {
                    Text(verbatim: name)
                        .font(.callout.weight(.semibold))
                        .lineLimit(1)
                        .truncationMode(.middle)
                    if let folder {
                        Text(verbatim: folder)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .help(path)

                if workspace.hasChanges {
                    HStack(spacing: 4) {
                        Circle().fill(.orange).frame(width: 6, height: 6).accessibilityHidden(true)
                        Text("Non salvato").font(.caption).foregroundStyle(.secondary)
                    }
                    .fixedSize()
                }
                Button("Ricarica file", systemImage: "arrow.counterclockwise") { workspace.request(.openFile(path)) }
                    .labelStyle(.iconOnly)
                    .help("Ricarica dal disco")
                    .disabled(workspace.busy)
            }
            .padding(.horizontal, 14)
            .frame(height: 52)
            .background(Color(nsColor: .controlBackgroundColor))
            Divider()

            CodeEditor(text: $workspace.text, path: path, isEditable: !workspace.busy)
                .id(path)
        }
    }

    private func expandSelectedFile() {
        guard let path = workspace.openPath else { return }
        var prefix = ""
        for component in path.split(separator: "/").dropLast() {
            prefix = prefix.isEmpty ? String(component) : "\(prefix)/\(component)"
            expandedFolders.insert(prefix)
        }
    }
}

private struct FileTreeItem: View {
    let node: FileNode
    let openPath: String?
    let busy: Bool
    @Binding var expanded: Set<String>
    let open: (String) -> Void

    var body: some View {
        Group {
            if let children = node.children {
                DisclosureGroup(isExpanded: isExpanded) {
                    ForEach(children) { child in
                        FileTreeItem(node: child, openPath: openPath, busy: busy, expanded: $expanded, open: open)
                    }
                } label: {
                    rowLabel(icon: "folder", iconColor: .accentColor)
                }
            } else {
                Button { open(node.path) } label: {
                    rowLabel(icon: "doc.text", iconColor: node.path == openPath ? .accentColor : .secondary)
                        .padding(.horizontal, 4)
                        .background {
                            if node.path == openPath {
                                RoundedRectangle(cornerRadius: 5).fill(Color.accentColor.opacity(0.14))
                            }
                        }
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(node.path == openPath ? .isSelected : [])
                .disabled(busy)
            }
        }
        .listRowSeparator(.hidden)
    }

    private func rowLabel(icon: String, iconColor: Color) -> some View {
        HStack(spacing: 7) {
            Image(systemName: icon)
                .foregroundStyle(iconColor)
                .frame(width: 14)
                .accessibilityHidden(true)
            Text(verbatim: node.name)
                .lineLimit(1)
                .truncationMode(.middle)
        }
        .font(.callout)
        .frame(maxWidth: .infinity, minHeight: 23, alignment: .leading)
        .help(node.path)
    }

    private var isExpanded: Binding<Bool> {
        Binding {
            expanded.contains(node.path)
        } set: { value in
            if value { expanded.insert(node.path) }
            else { expanded.remove(node.path) }
        }
    }
}
