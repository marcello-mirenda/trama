import SwiftUI

struct SkillsView: View {
    @ObservedObject var workspace: Workspace
    let openSkill: SkillFile?

    private var selection: Binding<String?> {
        Binding {
            openSkill?.path
        } set: { path in
            if let path, path != workspace.openPath { workspace.request(.openFile(path)) }
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("Skills")
                .font(.title2.weight(.semibold))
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
    }

    private var skillList: some View {
        List(selection: selection) {
            ForEach(SkillFile.Provider.allCases, id: \.self) { provider in
                let entries = workspace.skills.filter { $0.provider == provider }
                if !entries.isEmpty {
                    Section(provider.title) {
                        ForEach(entries) { skill in
                            VStack(alignment: .leading, spacing: 3) {
                                Text(verbatim: skill.name).font(.callout.weight(.medium))
                                if !skill.scope.isEmpty {
                                    Text(verbatim: skill.scope).font(.caption).foregroundStyle(TramaTheme.muted)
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
