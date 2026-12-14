import SwiftUI

struct PullRequestSheet: View {
    let client: LocalClient?
    let project: String
    let branch: GitProposalBranch
    @Environment(\.dismiss) private var dismiss
    @State private var draft: PullRequestDraft?
    @State private var publishing = false
    @State private var failure: String?
    @State private var link: URL?

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            Text("GitHub pull request").font(.title2.bold())
            Text("\(branch.branch) → \(branch.target)").font(.callout.monospaced())
            if let link {
                Link("View pull request on GitHub ↗", destination: link)
            } else if let value = Binding($draft) {
                Text("Review the details below before pushing to \(value.wrappedValue.repository).")
                TextField("Title", text: value.title)
                TextEditor(text: value.body)
                    .font(.body.monospaced())
                    .frame(height: 300)
                    .border(.secondary.opacity(0.35))
                    .accessibilityLabel("Pull request description")
            } else if failure == nil {
                ProgressView()
            }
            if let failure {
                Text(failure).foregroundStyle(.red).fixedSize(horizontal: false, vertical: true)
            }
            HStack {
                Spacer()
                Button(link == nil ? "Cancel" : "Done") { dismiss() }
                    .keyboardShortcut(.cancelAction)
                if let draft, link == nil {
                    Button(publishing ? "Publishing…" : "Push branch and create PR") {
                        publish(draft)
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(draft.title.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ||
                              draft.body.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
        .padding(24)
        .frame(width: 600)
        .disabled(publishing)
        .interactiveDismissDisabled(publishing)
        .task {
            do {
                guard let client else { throw LocalError.unavailable }
                let loaded = try await client.pullRequestDraft(project: project, id: branch.id)
                guard loaded.commit == branch.commit else {
                    failure = "The proposal changed. Refresh the repository and try again."
                    return
                }
                draft = loaded
            } catch {
                failure = error.localizedDescription
            }
        }
    }

    private func publish(_ draft: PullRequestDraft) {
        guard let client, !publishing else { return }
        publishing = true
        failure = nil
        Task {
            defer { publishing = false }
            do {
                link = try await client.publish(project: project, id: branch.id, draft: draft)
            } catch {
                failure = error.localizedDescription
            }
        }
    }
}
