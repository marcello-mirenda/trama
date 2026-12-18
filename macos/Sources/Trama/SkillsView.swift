import SwiftUI

struct SkillsView: View {
    @ObservedObject var workspace: Workspace
    let openSkill: SkillFile?

    @State private var creating = false
    @State private var deleting = false
    @State private var editingReviewerModels = false

    private var selection: Binding<String?> {
        Binding {
            openSkill?.path
        } set: { path in
            if let path, path != workspace.openPath { workspace.request(.openFile(path)) }
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("Skills").font(TramaTheme.emphasis)
                Spacer()
                if openSkill?.path == ".agents/skills/review-go-changes/SKILL.md" {
                    Button("Reviewer models…", systemImage: "person.2") { editingReviewerModels = true }
                }
                if openSkill != nil {
                    Button("Delete Skill", systemImage: "trash", role: .destructive) { deleting = true }
                }
                Button("New Skill", systemImage: "plus") { creating = true }
            }
            .disabled(workspace.busy)
            .padding(.horizontal, 16)
            .padding(.vertical, 12)
            TramaDivider()

            if workspace.skills.isEmpty && openSkill == nil {
                ContentUnavailableView {
                    Label("No project skills", systemImage: "sparkles")
                } description: {
                    Text("Skills are stored in .agents/skills/<name>/SKILL.md or .claude/skills/<name>/SKILL.md.")
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                HSplitView {
                    skillList
                        .frame(minWidth: 165, idealWidth: 230, maxWidth: 300, maxHeight: .infinity)
                        .background(TramaTheme.sidebar)
                    Group {
                        if let openSkill {
                            ProjectFileEditor(workspace: workspace, path: openSkill.path, title: openSkill.name, icon: "sparkles")
                        } else {
                            ContentUnavailableView("Select a skill", systemImage: "doc.text")
                        }
                    }
                    .frame(minWidth: 305, maxWidth: .infinity, maxHeight: .infinity)
                    .background(TramaTheme.editor)
                }
            }
        }
        .background(TramaTheme.canvas)
        .sheet(isPresented: $creating) {
            NewSkillView { path in
                creating = false
                workspace.request(.createSkill(path))
            }
        }
        .sheet(isPresented: $editingReviewerModels) {
            ExecutionSettingsEditor(agent: "codex", settings: workspace.project?.executionProfile?.codex ?? ExecutionSettings(),
                                    showsReviewers: true, reviewersOnly: true,
                                    save: { try await workspace.saveExecutionSettings($0, agent: "codex") })
        }
        .alert("Delete skill?", isPresented: $deleting, presenting: openSkill) { skill in
            Button("Delete", role: .destructive) { workspace.deleteSkill(skill) }
            Button("Cancel", role: .cancel) {}
        } message: { skill in
            Text("Delete \(skill.path) and discard any unsaved edits? Other files in the folder will be kept.")
        }
    }

    private var skillList: some View {
        List(selection: selection) {
            ForEach(SkillFile.Provider.allCases, id: \.self) { provider in
                let entries = workspace.skills.filter { $0.provider == provider }
                if !entries.isEmpty {
                    Section(provider.title) {
                        ForEach(entries) { skill in
                            VStack(alignment: .leading, spacing: 3) {
                                Text(verbatim: skill.name).font(TramaTheme.emphasis)
                                if !skill.scope.isEmpty {
                                    Text(verbatim: skill.scope).font(TramaTheme.font).foregroundStyle(TramaTheme.muted)
                                }
                            }
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .help(skill.path)
                            .tag(skill.path)
                        }
                    }
                }
            }
        }
        .listStyle(.sidebar)
        .scrollContentBackground(.hidden)
        .accessibilityLabel("Project skills")
        .disabled(workspace.busy)
    }
}

private struct NewSkillView: View {
    @Environment(\.dismiss) private var dismiss
    @State private var provider = SkillFile.Provider.codex
    @State private var name = ""
    let create: (String) -> Void

    private var validName: Bool {
        (1...64).contains(name.utf8.count) && name.wholeMatch(of: #/[a-z0-9]+(-[a-z0-9]+)*/#) != nil
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text("New Skill").font(TramaTheme.emphasis)
            Picker("Provider", selection: $provider) {
                ForEach(SkillFile.Provider.allCases, id: \.self) { Text($0.title).tag($0) }
            }
            TextField("Skill name", text: $name, prompt: Text("review-changes"))
            Text("Use up to 64 lowercase letters or digits, with single hyphens between words.")
                .font(TramaTheme.font).foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            HStack {
                Spacer()
                Button("Cancel") { dismiss() }.keyboardShortcut(.cancelAction)
                Button("Create") { create("\(provider.rawValue)/skills/\(name)/SKILL.md") }
                    .keyboardShortcut(.defaultAction)
                    .disabled(!validName)
            }
        }
        .padding(24)
        .frame(width: 380)
    }
}
