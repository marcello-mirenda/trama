import AppKit
import SwiftUI

private enum Theme: String {
    case light, black
}

@main
struct TramaApp: App {
    @AppStorage("theme") private var theme: Theme = .black
    @StateObject private var workspace = Workspace()
    @State private var showsCommandPalette = false
    @NSApplicationDelegateAdaptor private var delegate: TramaAppDelegate

    var body: some Scene {
        Window("Trama", id: "workspace") {
            ProjectView(workspace: workspace, showsCommandPalette: $showsCommandPalette)
                .environment(\.locale, Locale(identifier: "en"))
                .font(TramaTheme.font)
                .preferredColorScheme(theme == .light ? .light : .dark)
                .foregroundStyle(TramaTheme.text)
                .tint(TramaTheme.accent)
                .frame(minWidth: 740, minHeight: 470)
                .onAppear {
                    delegate.workspace = workspace
                    workspace.restoreLastProject()
                }
        }
        .defaultSize(width: 1120, height: 720)
        .commands {
            CommandGroup(after: .toolbar) {
                Button("Command Palette…") { showsCommandPalette = true }
                    .keyboardShortcut("k", modifiers: .command)
                    .disabled(workspace.busy)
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
        guard unsaved else { return .terminateNow }
        let alert = NSAlert()
        alert.messageText = "Unsaved changes"
        alert.informativeText = "Your unsaved file edits will be lost."
        alert.addButton(withTitle: "Cancel")
        alert.addButton(withTitle: "Quit anyway")
        return alert.runModal() == .alertSecondButtonReturn ? .terminateNow : .terminateCancel
    }
}
