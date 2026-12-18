import AppKit
import SwiftUI

private enum Theme: String {
    case light, black
}

@main
struct TramaApp: App {
    @AppStorage("theme") private var theme: Theme = .black
    @StateObject private var workspace = Workspace()
    @NSApplicationDelegateAdaptor private var delegate: TramaAppDelegate

    var body: some Scene {
        Window("Trama", id: "workspace") {
            ProjectView(workspace: workspace)
                .environment(\.locale, Locale(identifier: "en"))
                .font(TramaTheme.font)
                .preferredColorScheme(theme == .light ? .light : .dark)
                .foregroundStyle(TramaTheme.text)
                .tint(TramaTheme.accent)
                .frame(minWidth: 740, minHeight: 470)
                .onAppear { delegate.workspace = workspace }
        }
        .defaultSize(width: 1120, height: 720)
        .commands {
            CommandGroup(after: .toolbar) {
                Picker("Theme", selection: $theme) {
                    Text("Light").tag(Theme.light)
                    Text("Black").tag(Theme.black)
                }
                .pickerStyle(.menu)
            }
            CommandGroup(replacing: .newItem) {
                Button("New Project…") { workspace.request(.createProject) }
                    .keyboardShortcut("n")
                    .disabled(workspace.busy)
                Button("Open Project…") { workspace.request(.chooseProject) }
                    .keyboardShortcut("o")
                    .disabled(workspace.busy)
            }
            CommandGroup(replacing: .saveItem) {
                Button("Save File") { workspace.save() }
                    .keyboardShortcut("s")
                    .disabled(!workspace.hasChanges || workspace.busy)
            }
        }
    }
}

@MainActor
final class TramaAppDelegate: NSObject, NSApplicationDelegate {
    weak var workspace: Workspace?

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        let unsaved = workspace?.hasChanges == true
        let pending = workspace?.hasPendingProposal == true
        guard unsaved || pending else { return .terminateNow }
        let alert = NSAlert()
        alert.messageText = pending ? "Open proposals" : "Unsaved changes"
        var consequences: [String] = []
        if unsaved { consequences.append("Your unsaved file edits will be lost.") }
        if pending { consequences.append("Proposals still under review will be discarded.") }
        alert.informativeText = consequences.joined(separator: " ")
        alert.addButton(withTitle: "Cancel")
        alert.addButton(withTitle: "Quit anyway")
        return alert.runModal() == .alertSecondButtonReturn ? .terminateNow : .terminateCancel
    }
}
