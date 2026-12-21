import SwiftUI

struct ClaudeActivityStatus: View {
    let goal: GoalInfo

    private var message: String {
        if goal.stopRequested == true { return "Stopping Claude Code…" }
        if let live = goal.liveActivity { return live }
        if let active = goal.activity?.last(where: { $0.state == .running }) {
            if let detail = active.detail { return "\(active.message) · \(detail)" }
            return active.message
        }
        if goal.activity?.isEmpty != false { return "Starting Claude Code…" }
        return "Waiting for the next update from Claude Code…"
    }

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            ProgressView()
                .controlSize(.small)
                .accessibilityHidden(true)
            Text(verbatim: message)
                .lineLimit(4)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
            TimelineView(.periodic(from: .now, by: 1)) { context in
                let lastUpdate = Date(timeIntervalSince1970: Double(goal.updatedAt) / 1000)
                let age = Duration.seconds(max(0, context.date.timeIntervalSince(lastUpdate)))
                Text("Last update · \(age.formatted(.time(pattern: .minuteSecond)))")
                    .foregroundStyle(TramaTheme.muted)
                    .monospacedDigit()
                    .fixedSize()
            }
        }
        .font(TramaTheme.font)
        .padding(10)
        .background(TramaTheme.panel, in: RoundedRectangle(cornerRadius: 7))
    }
}

struct GoalActivityView: View {
    let events: [GoalActivity]
    var followsLatest = false

    var body: some View {
        if events.isEmpty {
            ContentUnavailableView("Waiting for activity", systemImage: "ellipsis.bubble")
        } else {
            ScrollViewReader { reader in
                ScrollView {
                    VStack(spacing: 0) {
                        GoalActivityRows(events: events).padding(14)
                        Color.clear.frame(height: 1).id("activity-end").accessibilityHidden(true)
                    }
                }
                .onChange(of: events, initial: true) {
                    if followsLatest { reader.scrollTo("activity-end", anchor: .bottom) }
                }
                .background(TramaTheme.editor, in: RoundedRectangle(cornerRadius: 10))
                .overlay { RoundedRectangle(cornerRadius: 10).strokeBorder(TramaTheme.border) }
            }
        }
    }
}

struct GoalActivityRows: View {
    let events: [GoalActivity]

    var body: some View {
        LazyVStack(alignment: .leading, spacing: 10) {
            ForEach(sections) { section in
                if section.isRoutine {
                    RoutineCommands(events: section.events)
                } else if let event = section.events.first {
                    ActivityLine(event: event)
                }
            }
        }
    }

    private struct Section: Identifiable {
        let id: Int
        let isRoutine: Bool
        var events: [GoalActivity]
    }

    private var sections: [Section] {
        var result: [Section] = []
        for event in events {
            let routine = event.kind == "command" && !event.failed
            if routine, let index = result.indices.last, result[index].isRoutine {
                result[index].events.append(event)
            } else {
                result.append(Section(id: event.id, isRoutine: routine, events: [event]))
            }
        }
        return result
    }
}

private struct RoutineCommands: View {
    let events: [GoalActivity]
    @State private var expanded = false

    private var running: Int { events.filter { $0.state == .running }.count }
    private var legacy: Bool { events.contains { $0.state == nil } }

    var body: some View {
        DisclosureGroup(isExpanded: $expanded) {
            VStack(alignment: .leading, spacing: 8) {
                ForEach(events) { ActivityLine(event: $0) }
            }
            .padding(.top, 8)
        } label: {
            HStack(spacing: 8) {
                Label(legacy ? "Command events (\(events.count))" : "Background commands (\(events.count))", systemImage: "terminal")
                    .font(TramaTheme.emphasis)
                Spacer(minLength: 4)
                if running > 0 {
                    Text("\(running) running").font(TramaTheme.font)
                }
            }
            .foregroundStyle(TramaTheme.muted)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 7)
        .background(TramaTheme.raised, in: RoundedRectangle(cornerRadius: 7))
    }
}

private struct ActivityLine: View {
    let event: GoalActivity

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            summary
            if event.failed && (event.kind == "command" || event.kind == "check" || event.output != nil) {
                DisclosureGroup {
                    errorDetails
                } label: {
                    Text("Error details")
                        .font(TramaTheme.emphasis)
                        .foregroundStyle(TramaTheme.accent)
                }
                .padding(.leading, 25)
            }
        }
    }

    private var summary: some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Image(systemName: event.icon)
                .frame(width: 17)
                .foregroundStyle(event.failed ? TramaTheme.failure : TramaTheme.muted)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 3) {
                Text(event.message)
                    .font(event.kind == "message" ? TramaTheme.font : TramaTheme.mono)
                    .fontWeight(event.kind == "check" || event.failed ? .semibold : .regular)
                    .textSelection(.enabled)
                if let detail = event.detail {
                    Text(detail).font(TramaTheme.mono).foregroundStyle(TramaTheme.muted).textSelection(.enabled)
                }
                if let model = event.model {
                    Text(model).font(TramaTheme.font).foregroundStyle(TramaTheme.muted).textSelection(.enabled)
                }
                if let requested = event.requestedModel, requested != event.model {
                    Text("Requested model · \(requested)").font(TramaTheme.font).foregroundStyle(TramaTheme.muted).textSelection(.enabled)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if let state = event.state {
                Text(outcome(for: state))
                    .font(TramaTheme.emphasis)
                    .foregroundStyle(event.failed ? TramaTheme.failure : state == .succeeded ? TramaTheme.success : TramaTheme.muted)
                    .fixedSize()
            }
            Text(event.date, format: .dateTime.hour().minute().second())
                .font(TramaTheme.font)
                .foregroundStyle(TramaTheme.muted)
                .fixedSize()
        }
        .font(TramaTheme.font)
    }

    private var errorDetails: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let command = event.command {
                diagnosticSection("Command", text: command)
            }
            if let output = event.output {
                diagnosticSection("Output", text: output)
            } else {
                Text(event.command == nil ? "Command output was not recorded for this event." : "No output was reported.")
                    .font(TramaTheme.font)
                    .foregroundStyle(TramaTheme.muted)
            }
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(TramaTheme.panel, in: RoundedRectangle(cornerRadius: 6))
        .overlay { RoundedRectangle(cornerRadius: 6).strokeBorder(TramaTheme.border) }
        .padding(.top, 5)
    }

    private func diagnosticSection(_ title: String, text: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title)
                .font(TramaTheme.emphasis)
                .foregroundStyle(TramaTheme.muted)
            Text(verbatim: text)
                .font(TramaTheme.mono)
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
    }

    private func outcome(for state: GoalActivity.State) -> String {
        if state == .failed, let code = event.exitCode { return "Failed · exit \(code)" }
        if let duration = event.duration { return "\(state.label) · \(duration.formatted(.time(pattern: .minuteSecond)))" }
        return state.label
    }
}
