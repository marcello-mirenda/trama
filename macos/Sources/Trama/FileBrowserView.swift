import SwiftUI

struct FileBrowserView: View {
    @ObservedObject var workspace: Workspace
    @State private var expandedFolders: Set<String> = []

    var body: some View {
        HSplitView {
            browser.frame(minWidth: 160, idealWidth: 210, maxWidth: 265, maxHeight: .infinity)
            Group {
                if let path = workspace.openPath {
                    ProjectFileEditor(workspace: workspace, path: path)
                } else {
                    ContentUnavailableView("Select a file", systemImage: "doc.text")
                }
            }
            .frame(minWidth: 305, maxWidth: .infinity, maxHeight: .infinity)
            .background(TramaTheme.editor)
        }
        .onChange(of: workspace.openPath, initial: true) { expandSelectedFile() }
    }

    private var browser: some View {
        VStack(spacing: 0) {
            HStack {
                Label("Project Files", systemImage: "folder")
                    .font(.callout.weight(.semibold))
                    .lineLimit(1)
                Spacer(minLength: 4)
                if let count = workspace.project?.files.count, count > 0 {
                    Text(count.formatted())
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(TramaTheme.muted)
                        .accessibilityLabel(count == 1 ? "1 file" : "\(count) files")
                }
            }
            .padding(.horizontal, 12)
            .frame(height: 52)
            TramaDivider()

            if workspace.files.isEmpty {
                ContentUnavailableView("No files", systemImage: "doc")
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
                .accessibilityLabel("File tree")
            }
        }
        .background(TramaTheme.sidebar)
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

struct ProjectFileEditor: View {
    @ObservedObject var workspace: Workspace
    let path: String
    var title: String? = nil
    var icon = "doc.text"

    var body: some View {
        let name = path.split(separator: "/").last.map(String.init) ?? path
        let folder = path.lastIndex(of: "/").map { String(path[..<$0]) }

        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Image(systemName: icon)
                    .foregroundStyle(TramaTheme.accent)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 3) {
                    Text(verbatim: title ?? name)
                        .font(.callout.weight(.semibold))
                        .lineLimit(1)
                        .truncationMode(.middle)
                    if let folder {
                        Text(verbatim: folder)
                            .font(.caption)
                            .foregroundStyle(TramaTheme.muted)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .help(path)

                if workspace.hasChanges {
                    HStack(spacing: 4) {
                        Circle().fill(TramaTheme.warning).frame(width: 6, height: 6).accessibilityHidden(true)
                        Text("Unsaved").font(.caption).foregroundStyle(TramaTheme.warning)
                    }
                    .fixedSize()
                }
                Button("Reload file", systemImage: "arrow.counterclockwise") { workspace.request(.openFile(path)) }
                    .labelStyle(.iconOnly)
                    .help("Reload from disk")
                    .disabled(workspace.busy)
            }
            .padding(.horizontal, 14)
            .frame(height: 52)
            .background(TramaTheme.panel)
            TramaDivider()

            CodeEditor(text: $workspace.text, path: path, isEditable: !workspace.busy)
                .id(path)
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
                    rowLabel(icon: "folder", iconColor: TramaTheme.accent)
                }
            } else {
                Button { open(node.path) } label: {
                    rowLabel(icon: "doc.text", iconColor: node.path == openPath ? TramaTheme.accent : TramaTheme.muted)
                        .padding(.horizontal, 4)
                        .background {
                            if node.path == openPath {
                                RoundedRectangle(cornerRadius: 5).fill(TramaTheme.selection)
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
