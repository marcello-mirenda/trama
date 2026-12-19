import SwiftUI

struct ReviewRevisionDiffView: View {
    let goal: GoalInfo
    let proposal: Proposal
    let review: DiffReviewActions
    let loadComparison: (String) async throws -> Proposal

    @State private var selection: Int?
    @State private var comparison: Proposal?
    @State private var loadedNumber: Int?
    @State private var comparisonError: String?

    private var revisions: [ReviewRevision] { proposal.reviewRevisions ?? [] }
    private var current: ReviewRevision? { revisions.last }
    private var earlier: [ReviewRevision] { Array(revisions.dropLast()) }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let current, goal.isDevelopment {
                HStack(spacing: 12) {
                    Picker("Compare with", selection: $selection) {
                        Text("Base (\(goal.branch)) · \(goal.baseCommit.prefix(8))").tag(nil as Int?)
                        ForEach(earlier.reversed()) { revision in
                            Text(revision.label).tag(Optional(revision.number))
                        }
                    }
                    .frame(maxWidth: 280, alignment: .leading)
                    Image(systemName: "arrow.right").foregroundStyle(TramaTheme.muted)
                    Text(current.label).font(TramaTheme.emphasis).help("Current proposal")
                    Spacer(minLength: 0)
                    if let previous = earlier.last, selection != previous.number {
                        Button("Previous revision") { selection = previous.number }
                            .buttonStyle(TramaButtonStyle.secondary)
                    }
                }
                if selection != nil {
                    Text("Accept to branch uses the full current proposal. Switch to Base to add comments.")
                        .font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                }
            }
            if let selection {
                if loadedNumber == selection, let comparison {
                    if comparison.files.isEmpty {
                        ContentUnavailableView("No changes between revisions", systemImage: "equal.circle")
                    } else {
                        DiffFilesView(files: comparison.files)
                    }
                } else if loadedNumber == selection, let comparisonError {
                    ContentUnavailableView("Comparison unavailable", systemImage: "exclamationmark.triangle",
                                           description: Text(comparisonError))
                } else {
                    ProgressView("Comparing revisions…")
                }
            } else if proposal.files.isEmpty {
                ContentUnavailableView(goal.isDevelopment ? "No changes to merge" : "No result artifact", systemImage: "doc")
            } else {
                DiffFilesView(files: proposal.files, review: review)
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .task(id: selection) {
            comparison = nil
            comparisonError = nil
            loadedNumber = nil
            guard let selection, let previous = earlier.first(where: { $0.number == selection }) else { return }
            do {
                let result = try await loadComparison(previous.revision)
                guard !Task.isCancelled else { return }
                comparison = result
            } catch {
                guard !Task.isCancelled else { return }
                comparisonError = error.localizedDescription
            }
            loadedNumber = selection
        }
    }
}
