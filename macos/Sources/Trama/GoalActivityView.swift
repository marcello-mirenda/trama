import SwiftUI

struct GoalActivityView: View {
    let events: [GoalActivity]
    var followsLatest = false

    var body: some View {
        if events.isEmpty {
            ContentUnavailableView("In attesa di attività", systemImage: "ellipsis.bubble")
        } else {
            ScrollViewReader { reader in
                ScrollView {
                    GoalActivityRows(events: events).padding(14)
                }
                .onChange(of: events.last?.id, initial: true) {
                    if followsLatest, let id = events.last?.id { reader.scrollTo(id, anchor: .bottom) }
                }
                .background(Color(nsColor: .controlBackgroundColor), in: RoundedRectangle(cornerRadius: 10))
            }
        }
    }
}

struct GoalActivityRows: View {
    let events: [GoalActivity]

    var body: some View {
        LazyVStack(alignment: .leading, spacing: 9) {
            ForEach(events) { event in
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    Image(systemName: event.icon)
                        .frame(width: 17)
                        .foregroundStyle(event.kind == "error" ? Color.red : Color.secondary)
                        .accessibilityHidden(true)
                    Text(event.message)
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    Text(event.date, format: .dateTime.hour().minute().second())
                        .font(.caption.monospacedDigit())
                        .foregroundStyle(.secondary)
                }
                .font(.callout)
                .id(event.id)
            }
        }
    }
}
