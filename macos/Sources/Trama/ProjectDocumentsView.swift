import SwiftUI

struct ProjectDocumentsView: View {
    @ObservedObject var workspace: Workspace
    let openTask: (String) -> Void
    @State private var query = ""
    @State private var selection: String?
    @State private var detail: GoalInfo?
    @State private var error: String?

    private var documents: [GoalInfo] {
        workspace.tasks.filter { task in
            task.state == .accepted && !task.isDevelopment &&
                (query.isEmpty || task.displayTitle.localizedCaseInsensitiveContains(query) || task.taskKind.label.localizedCaseInsensitiveContains(query))
        }
    }

    var body: some View {
        VStack(spacing: 0) {
            HStack {
                Text("Project documents").font(TramaTheme.emphasis)
                Spacer()
                TextField("Search documents", text: $query).textFieldStyle(.roundedBorder).frame(maxWidth: 260)
            }
            .padding(18)
            TramaDivider()
            if documents.isEmpty {
                ContentUnavailableView(query.isEmpty ? "No approved documents" : "No matching documents", systemImage: "doc.text")
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                HSplitView {
                    List(documents, selection: $selection) { task in
                        TaskRow(task: task).tag(task.id)
                    }
                    .listStyle(.inset).scrollContentBackground(.hidden)
                    .frame(minWidth: 180, idealWidth: 240, maxWidth: 320, maxHeight: .infinity)
                    .background(TramaTheme.sidebar)
                    ScrollView {
                        if let detail, detail.id == selection {
                            VStack(alignment: .leading, spacing: 16) {
                                HStack {
                                    Text(detail.displayTitle).font(TramaTheme.emphasis)
                                    Spacer()
                                    Button("Open source task", systemImage: "arrow.up.right.square") { openTask(detail.id) }
                                        .buttonStyle(TramaButtonStyle.secondary)
                                }
                                TaskResultView(task: detail, followUps: workspace.tasks,
                                               createFollowUps: { items in workspace.createFollowUps(source: detail, items: items, completion: openTask) },
                                               openTask: openTask)
                                .disabled(workspace.busy)
                            }
                            .padding(20)
                        } else if let error {
                            Label(error, systemImage: "exclamationmark.triangle").foregroundStyle(TramaTheme.failure).padding(20)
                        } else if selection != nil {
                            ProgressView("Loading document…").padding(20)
                        }
                    }
                    .frame(minWidth: 280, maxWidth: .infinity, maxHeight: .infinity)
                }
            }
        }
        .background(TramaTheme.canvas)
        .onChange(of: documents.map(\.id), initial: true) {
            if !documents.contains(where: { $0.id == selection }) { selection = documents.first?.id }
        }
        .task(id: selection) {
            detail = nil
            error = nil
            guard let task = documents.first(where: { $0.id == selection }) else { return }
            do {
                let loaded = try await workspace.fetchTask(projectID: task.projectId, taskID: task.id)
                if !Task.isCancelled { detail = loaded }
            } catch {
                if !Task.isCancelled { self.error = error.localizedDescription }
            }
        }
    }
}
