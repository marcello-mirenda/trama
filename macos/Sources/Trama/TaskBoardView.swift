import SwiftUI

struct TaskBoardView: View {
    @ObservedObject var workspace: Workspace
    let selectTask: (String) -> Void

    private struct Column: Identifiable {
        let title: String
        let icon: String
        let states: [GoalInfo.State]
        var id: String { title }
    }

    private let columns = [
        Column(title: "Planned", icon: "calendar", states: [.planned]),
        Column(title: "Running", icon: "ellipsis.circle", states: [.running]),
        Column(title: "In Review", icon: "doc.text.magnifyingglass", states: [.review, .interrupted]),
        Column(title: "Ready to Merge", icon: "arrow.triangle.branch", states: [.queued]),
        Column(title: "Completed", icon: "checkmark.circle", states: [.accepted, .discarded])
    ]

    var body: some View {
        if workspace.tasks.isEmpty {
            ContentUnavailableView("No tasks yet", systemImage: "list.bullet.rectangle")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            GeometryReader { viewport in
                let width = max(174, (viewport.size.width - 84) / CGFloat(columns.count))
                ScrollView([.horizontal, .vertical]) {
                    HStack(alignment: .top, spacing: 12) {
                        ForEach(columns) { column in
                            let tasks = workspace.tasks.filter { column.states.contains($0.state) }
                            VStack(alignment: .leading, spacing: 10) {
                                HStack {
                                    Label(column.title, systemImage: column.icon)
                                        .font(.subheadline.weight(.semibold))
                                    Spacer()
                                    Text(tasks.count.formatted()).foregroundStyle(TramaTheme.muted)
                                }
                                ForEach(tasks) { task in
                                    TaskBoardCard(task: task, blockers: workspace.blockers(for: task)) {
                                        selectTask(task.id)
                                    }
                                    .disabled(workspace.busy)
                                }
                                if tasks.isEmpty {
                                    Text("No tasks").foregroundStyle(TramaTheme.muted)
                                        .frame(maxWidth: .infinity, minHeight: 65)
                                }
                            }
                            .padding(12)
                            .frame(width: width, alignment: .leading)
                            .background(TramaTheme.sidebar, in: RoundedRectangle(cornerRadius: 8))
                        }
                    }
                    .padding(18)
                }
            }
        }
    }
}

private struct TaskBoardCard: View {
    let task: GoalInfo
    let blockers: [String]
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            VStack(alignment: .leading, spacing: 8) {
                Label(task.taskKind.label, systemImage: task.taskKind.icon)
                    .font(.caption).foregroundStyle(TramaTheme.muted)
                Text(task.displayTitle)
                    .font(.subheadline.weight(.semibold)).lineLimit(3)
                Label(task.statusLabel, systemImage: task.statusIcon)
                    .foregroundStyle(task.state == .running ? TramaTheme.accent : TramaTheme.muted)
                if task.state == .planned {
                    if blockers.isEmpty {
                        Label("Ready to start", systemImage: "checkmark.circle")
                            .foregroundStyle(TramaTheme.success)
                    } else {
                        Label("Waiting for \(blockers.count) prerequisite(s)", systemImage: "link")
                            .foregroundStyle(TramaTheme.warning)
                            .help(blockers.joined(separator: "\n"))
                    }
                } else if task.checksRunning {
                    Label("Checks in progress", systemImage: "testtube.2").foregroundStyle(TramaTheme.accent)
                } else if task.hasFailedChecks(revision: task.revision) {
                    Label("Checks require attention", systemImage: "exclamationmark.triangle")
                        .foregroundStyle(TramaTheme.warning)
                }
                if task.agentId != nil {
                    Text(task.agentName).foregroundStyle(TramaTheme.muted)
                }
            }
            .font(.system(size: 12))
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
            .background(TramaTheme.panel, in: RoundedRectangle(cornerRadius: 6))
            .overlay { RoundedRectangle(cornerRadius: 6).strokeBorder(TramaTheme.border) }
        }
        .buttonStyle(.plain)
        .help(task.displayTitle)
    }
}

struct TaskDependenciesView: View {
    @ObservedObject var workspace: Workspace
    let selectTask: (String) -> Void

    private var levels: [[GoalInfo]] {
        let tasks = workspace.tasks.reversed()
        let identifiers = Set(tasks.map(\.id))
        var remaining = Array(tasks)
        var placed = Set<String>()
        var levels: [[GoalInfo]] = []
        while !remaining.isEmpty {
            let ready = remaining.filter { task in
                (task.dependsOn ?? []).allSatisfy { !identifiers.contains($0) || placed.contains($0) }
            }
            guard !ready.isEmpty else {
                levels.append(remaining)
                break
            }
            levels.append(ready)
            placed.formUnion(ready.map(\.id))
            remaining.removeAll { placed.contains($0.id) }
        }
        return levels
    }

    var body: some View {
        let levels = levels
        if levels.isEmpty {
            ContentUnavailableView("No tasks yet", systemImage: "point.3.connected.trianglepath")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else {
            VStack(alignment: .leading, spacing: 0) {
                HStack(spacing: 14) {
                    Label("\(workspace.readyDrafts.count) ready to start", systemImage: "checkmark.circle")
                        .foregroundStyle(TramaTheme.success)
                    Label("\(workspace.tasks.filter { $0.state == .planned && !workspace.blockers(for: $0).isEmpty }.count) waiting",
                          systemImage: "link")
                        .foregroundStyle(TramaTheme.warning)
                    Spacer()
                    Label("Prerequisite complete", systemImage: "arrow.right")
                        .foregroundStyle(TramaTheme.success)
                    Label("Waiting", systemImage: "arrow.right")
                        .foregroundStyle(TramaTheme.muted)
                }
                .padding(14)
                TramaDivider()
                graph(levels)
            }
        }
    }

    private func graph(_ levels: [[GoalInfo]]) -> some View {
        let stageByID = Dictionary(uniqueKeysWithValues: levels.enumerated().flatMap { index, tasks in
            tasks.map { ($0.id, index) }
        })
        return ScrollView([.horizontal, .vertical]) {
            HStack(alignment: .top, spacing: 52) {
                ForEach(levels.indices, id: \.self) { index in
                    VStack(alignment: .leading, spacing: 12) {
                        Text("Stage \(index + 1)").font(.subheadline.weight(.semibold))
                            .foregroundStyle(TramaTheme.muted)
                            .padding(.bottom, 20)
                        ForEach(levels[index]) { task in
                            TaskBoardCard(task: task, blockers: workspace.blockers(for: task)) {
                                selectTask(task.id)
                            }
                            .disabled(workspace.busy)
                            .anchorPreference(key: DependencyAnchors.self, value: .bounds) { [task.id: $0] }
                        }
                    }
                    .frame(width: 220, alignment: .leading)
                }
            }
            .backgroundPreferenceValue(DependencyAnchors.self) { anchors in
                GeometryReader { proxy in
                    Canvas { context, _ in
                        let top = anchors.values.map { proxy[$0].minY }.min() ?? 0
                        for task in levels.flatMap({ $0 }) {
                            guard let target = anchors[task.id] else { continue }
                            for prerequisite in task.dependsOn ?? [] {
                                guard let source = anchors[prerequisite] else { continue }
                                let start = CGPoint(x: proxy[source].maxX, y: proxy[source].midY)
                                let end = CGPoint(x: proxy[target].minX, y: proxy[target].midY)
                                let middle = (start.x + end.x) / 2
                                var path = Path()
                                path.move(to: start)
                                if let from = stageByID[prerequisite], let to = stageByID[task.id], to > from + 1 {
                                    // Keep edges spanning several stages above intervening task cards.
                                    let lane = top - CGFloat(8 + (to - from) % 4 * 5)
                                    path.addLine(to: CGPoint(x: start.x + 14, y: start.y))
                                    path.addLine(to: CGPoint(x: start.x + 14, y: lane))
                                    path.addLine(to: CGPoint(x: end.x - 14, y: lane))
                                    path.addLine(to: CGPoint(x: end.x - 14, y: end.y))
                                } else {
                                    path.addLine(to: CGPoint(x: middle, y: start.y))
                                    path.addLine(to: CGPoint(x: middle, y: end.y))
                                }
                                path.addLine(to: end)
                                path.move(to: CGPoint(x: end.x - 6, y: end.y - 4))
                                path.addLine(to: end)
                                path.addLine(to: CGPoint(x: end.x - 6, y: end.y + 4))
                                let completed = workspace.tasks.first(where: { $0.id == prerequisite })?.state == .accepted
                                context.stroke(path, with: .color(completed ? TramaTheme.success : TramaTheme.muted),
                                               style: StrokeStyle(lineWidth: 1.5, dash: completed ? [] : [4, 3]))
                            }
                        }
                    }
                    .allowsHitTesting(false)
                }
            }
            .padding(22)
        }
    }
}

private struct DependencyAnchors: PreferenceKey {
    static var defaultValue: [String: Anchor<CGRect>] = [:]

    static func reduce(value: inout [String: Anchor<CGRect>], nextValue: () -> [String: Anchor<CGRect>]) {
        value.merge(nextValue()) { _, new in new }
    }
}
