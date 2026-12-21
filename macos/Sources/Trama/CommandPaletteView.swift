import SwiftUI

struct CommandPaletteItem: Identifiable {
    let id: String
    let title: String
    let detail: String
    let icon: String
    let action: () -> Void
}

struct CommandPaletteView: View {
    let items: [CommandPaletteItem]
    let select: (CommandPaletteItem) -> Void
    @Environment(\.dismiss) private var dismiss
    @FocusState private var focused: Bool
    @State private var query = ""
    @State private var selection: String?

    private var results: [CommandPaletteItem] {
        let words = query.split(whereSeparator: \.isWhitespace)
        let matches = items.filter { item in
            words.allSatisfy { word in
                "\(item.title) \(item.detail)".localizedStandardContains(String(word))
            }
        }
        let search = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !search.isEmpty else { return Array(matches.prefix(80)) }
        let exact = matches.filter { $0.title.localizedCaseInsensitiveCompare(search) == .orderedSame }
        let others = matches.filter { $0.title.localizedCaseInsensitiveCompare(search) != .orderedSame }
        return Array((exact + others).prefix(80))
    }

    var body: some View {
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                Image(systemName: "magnifyingglass").foregroundStyle(TramaTheme.muted)
                TextField("Search tasks, files and actions", text: $query)
                    .textFieldStyle(.plain)
                    .font(.title3)
                    .focused($focused)
                    .onSubmit(activate)
                    .onKeyPress(.upArrow) { moveSelection(-1) }
                    .onKeyPress(.downArrow) { moveSelection(1) }
                Button("Close", systemImage: "xmark.circle.fill") { dismiss() }
                    .labelStyle(.iconOnly)
                    .buttonStyle(.plain)
                    .keyboardShortcut(.cancelAction)
            }
            .padding(16)
            TramaDivider()
            if results.isEmpty {
                ContentUnavailableView.search(text: query)
            } else {
                ScrollViewReader { proxy in
                    ScrollView {
                        LazyVStack(spacing: 3) {
                            ForEach(results) { item in
                                Button { select(item) } label: {
                                    HStack(spacing: 10) {
                                        Image(systemName: item.icon)
                                            .foregroundStyle(TramaTheme.accent)
                                            .frame(width: 20)
                                        VStack(alignment: .leading, spacing: 3) {
                                            Text(item.title).font(.subheadline.weight(.medium)).lineLimit(1)
                                            Text(item.detail).font(.caption).foregroundStyle(TramaTheme.muted)
                                                .lineLimit(1).truncationMode(.middle)
                                        }
                                        Spacer()
                                        if selection == item.id {
                                            Image(systemName: "return").foregroundStyle(TramaTheme.muted)
                                        }
                                    }
                                    .padding(8)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .background(selection == item.id ? TramaTheme.selection : .clear,
                                                in: RoundedRectangle(cornerRadius: 5))
                                }
                                .buttonStyle(.plain)
                                .id(item.id)
                            }
                        }
                        .padding(8)
                    }
                    .onChange(of: selection) {
                        if let selection { proxy.scrollTo(selection) }
                    }
                }
            }
            TramaDivider()
            HStack {
                Text("↑ ↓  Navigate")
                Text("↵  Open")
                Spacer()
                Text("esc  Close")
            }
            .font(.caption)
            .foregroundStyle(TramaTheme.muted)
            .padding(12)
        }
        .frame(width: 570, height: 390)
        .background(TramaTheme.panel)
        .onAppear { focused = true }
        .onChange(of: results.map(\.id), initial: true) {
            selection = results.first?.id
        }
    }

    private func moveSelection(_ direction: Int) -> KeyPress.Result {
        let matches = results
        guard !matches.isEmpty else { return .ignored }
        let index = matches.firstIndex(where: { $0.id == selection }) ?? 0
        selection = matches[max(0, min(index + direction, matches.count - 1))].id
        return .handled
    }

    private func activate() {
        if let result = results.first(where: { $0.id == selection }) {
            select(result)
        }
    }
}
