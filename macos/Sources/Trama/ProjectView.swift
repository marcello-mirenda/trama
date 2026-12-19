import SwiftUI

struct ProjectView: View {
    @ObservedObject var workspace: Workspace
    @State private var page: Page? = .supervisor
    @State private var lastReadSupervisorTime: Int64 = 0
    @State private var selectedTask: String?
    @State private var showsGoal = false
    @State private var taskDraft: TaskDraft?
    @State private var gitTab: GitPaneTab = .commits
    @State private var selectedBranch: String?
    @State private var selectedCommit: String?
    @State private var showsProjectFiles = false
    @State private var showsLocalChanges = false
    @State private var showsVerificationProfile = false
    @State private var showsModelRouting = false

    private enum Page: String, CaseIterable, Identifiable {
        case supervisor, overview, tasks, documents, skills, repository
        var id: Self { self }

        var label: String {
            switch self {
            case .supervisor: "Supervisor"
            case .overview: "Overview"
            case .tasks: "Tasks"
            case .documents: "Documents"
            case .skills: "Skills"
            case .repository: "Repository"
            }
        }

        var icon: String {
            switch self {
            case .supervisor: "person.2.wave.2"
            case .overview: "square.grid.2x2"
            case .tasks: "list.bullet.rectangle"
            case .documents: "books.vertical"
            case .skills: "sparkles"
            case .repository: "arrow.triangle.branch"
            }
        }
    }

    var body: some View {
        NavigationSplitView {
            List(Page.allCases, selection: $page) { item in
                HStack {
                    Label {
                        Text(item.label)
                    } icon: {
                        Image(systemName: item.icon)
                            .foregroundStyle(page == item ? TramaTheme.accent : TramaTheme.muted)
                    }
                    Spacer(minLength: 4)
                    if item == .supervisor, unreadSupervisorUpdates > 0 {
                        Text(unreadSupervisorUpdates.formatted())
                            .foregroundStyle(TramaTheme.accent)
                            .accessibilityLabel("\(unreadSupervisorUpdates) unread supervisor updates")
                    }
                    if item == .tasks, !workspace.tasks.isEmpty {
                        Text(workspace.tasks.count.formatted())
                            .font(TramaTheme.font)
                            .foregroundStyle(TramaTheme.muted)
                    }
                    if item == .documents {
                        let count = workspace.tasks.filter { $0.state == .accepted && !$0.isDevelopment }.count
                        if count > 0 { Text(count.formatted()).font(TramaTheme.font).foregroundStyle(TramaTheme.muted) }
                    }
                    if workspace.hasChanges, item == (openSkill == nil ? .repository : .skills) {
                        Image(systemName: "circle.fill").font(.system(size: 6))
                            .foregroundStyle(TramaTheme.warning)
                            .accessibilityLabel("Unsaved changes")
                    }
                }
                .tag(item)
            }
            .listStyle(.sidebar)
            .scrollContentBackground(.hidden)
            .background(TramaTheme.sidebar)
            .disabled(workspace.project == nil)
            .navigationTitle("Trama")
            .navigationSplitViewColumnWidth(min: 155, ideal: 185, max: 220)
        } detail: {
            if let project = workspace.project {
                switch page ?? .supervisor {
                case .supervisor:
                    SupervisorView(workspace: workspace, openTask: showTask)
                case .overview:
                    DashboardView(
                        project: project, tasks: workspace.tasks, busy: workspace.busy,
                        regeneratingAnalysis: workspace.regeneratingAnalysis,
                        openTask: showTask, goalAction: openGoal, regenerateAnalysis: workspace.regenerateAnalysis,
                        openLocalChanges: { showsLocalChanges = true },
                        configureVerification: { showsVerificationProfile = true }
                    )
                case .tasks:
                    TaskHistoryView(workspace: workspace, selection: $selectedTask, newGoal: openGoal,
                                    openGoal: openExistingGoal)
                case .documents:
                    ProjectDocumentsView(workspace: workspace, openTask: showTask)
                case .skills:
                    SkillsView(workspace: workspace, openSkill: openSkill)
                case .repository:
                    GitPane(
                        workspace: workspace, project: project, tab: $gitTab,
                        selectedBranch: $selectedBranch, selectedCommit: $selectedCommit,
                        showsProjectFiles: $showsProjectFiles, openLocalChanges: { showsLocalChanges = true }
                    )
                }
            } else {
                ContentUnavailableView {
                    Label("Open or create a Git project", systemImage: "folder")
                } description: {
                    Text("Explore the project and track objectives, results, and tests.")
                } actions: {
                    Button("Open Project") { workspace.request(.chooseProject) }
                        .buttonStyle(TramaButtonStyle.primary)
                        .disabled(workspace.busy)
                    Button("New Project") { workspace.request(.createProject) }
                        .buttonStyle(TramaButtonStyle.secondary)
                        .disabled(workspace.busy)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .background(TramaTheme.canvas)
            }
        }
        .navigationTitle(workspace.project.map { URL(fileURLWithPath: $0.root).lastPathComponent } ?? "Trama")
        .toolbar {
            ToolbarItemGroup(placement: .navigation) {
                Button("Open Project", systemImage: "folder") { workspace.request(.chooseProject) }
                    .disabled(workspace.busy)
                Button("New Project", systemImage: "folder.badge.plus") { workspace.request(.createProject) }
                    .disabled(workspace.busy)
            }
            ToolbarItemGroup(placement: .primaryAction) {
                if workspace.busy { ProgressView().controlSize(.small) }
                Button("Refresh project", systemImage: "arrow.clockwise") { workspace.refresh() }
                    .disabled(workspace.project == nil || workspace.busy)
                Button("Model routing", systemImage: "cpu") { showsModelRouting = true }
                    .disabled(workspace.project == nil || workspace.busy)
                if (page == .repository && showsProjectFiles) || (page == .skills && openSkill != nil) {
                    Button("Save File", systemImage: "square.and.arrow.down") { workspace.save() }
                        .disabled(!workspace.hasChanges || workspace.busy)
                }
            }
        }
        .onChange(of: workspace.project?.id) {
            page = .supervisor
            lastReadSupervisorTime = 0
            selectedTask = nil
            gitTab = workspace.project?.proposals?.isEmpty == false ? .branches : .commits
            selectedBranch = nil
            selectedCommit = nil
            showsProjectFiles = false
        }
        .onChange(of: page) { markSupervisorUpdatesRead() }
        .onChange(of: workspace.supervisor?.updates.last?.time) { markSupervisorUpdatesRead() }
        .sheet(isPresented: $showsGoal, onDismiss: selectLatestTask) { GoalView(workspace: workspace, draft: taskDraft, openCreatedTask: showTask) }
        .sheet(isPresented: $showsLocalChanges) { LocalChangesView(workspace: workspace) }
        .sheet(isPresented: $showsVerificationProfile) {
            VerificationProfileEditor(profile: workspace.project?.verificationProfile,
                                      suggestions: workspace.project?.suggestedChecks ?? [],
                                      save: workspace.saveVerificationProfile)
        }
        .sheet(isPresented: $showsModelRouting) {
            ModelRoutingEditor(configured: workspace.routingConfigured, save: workspace.saveRoutingKey)
        }
        .alert("Unsaved changes", isPresented: showDiscard, presenting: workspace.pendingAction) { action in
            Button("Discard changes", role: .destructive) { workspace.perform(action) }
            Button("Cancel", role: .cancel) { workspace.pendingAction = nil }
        } message: { _ in
            Text("Continuing will discard your edits to the current file.")
        }
        .alert("Operation failed", isPresented: showError) {
            Button("OK") { workspace.errorMessage = nil }
        } message: {
            Text(workspace.errorMessage ?? "")
        }
    }

    private var unreadSupervisorUpdates: Int {
        guard page != .supervisor else { return 0 }
        return workspace.supervisor?.updates.filter { $0.time > lastReadSupervisorTime }.count ?? 0
    }

    private func markSupervisorUpdatesRead() {
        if page == .supervisor, let time = workspace.supervisor?.updates.last?.time {
            lastReadSupervisorTime = max(lastReadSupervisorTime, time)
        }
    }

    private var openSkill: SkillFile? { workspace.openPath.flatMap(SkillFile.init(path:)) }

    private func openGoal() {
        taskDraft = nil
        workspace.newGoal()
        showsGoal = true
    }

    private func openExistingGoal(_ id: String) {
        taskDraft = nil
        if let task = workspace.tasks.first(where: { $0.id == id }), task.state == .planned {
            taskDraft = TaskDraft(task: task)
            workspace.newGoal()
        } else {
            workspace.openTask(id)
        }
        showsGoal = true
    }

    private func showTask(_ id: String) {
        selectedTask = id
        page = .tasks
    }

    private func selectLatestTask() {
        guard let goal = workspace.goal else { return }
        defer { workspace.newGoal() }
        if goal.state == .queued {
            gitTab = .branches
            selectedBranch = goal.id
            showsProjectFiles = false
            page = .repository
        } else {
            showTask(goal.id)
        }
    }

    private var showDiscard: Binding<Bool> {
        Binding(get: { workspace.pendingAction != nil }, set: { if !$0 { workspace.pendingAction = nil } })
    }

    private var showError: Binding<Bool> {
        Binding(get: { workspace.errorMessage != nil }, set: { if !$0 { workspace.errorMessage = nil } })
    }
}
