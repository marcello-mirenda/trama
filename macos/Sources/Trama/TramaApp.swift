import AppKit
import SwiftUI

@main
struct TramaApp: App {
    @StateObject private var workspace = Workspace()
    @NSApplicationDelegateAdaptor private var delegate: TramaAppDelegate

    var body: some Scene {
        Window("Trama", id: "workspace") {
            ProjectView(workspace: workspace)
                .frame(minWidth: 740, minHeight: 470)
                .onAppear { delegate.workspace = workspace }
        }
        .defaultSize(width: 1120, height: 720)
        .commands {
            CommandGroup(replacing: .newItem) {
                Button("Apri progetto…") { workspace.request(.chooseProject) }
                    .keyboardShortcut("o")
                    .disabled(workspace.busy)
            }
            CommandGroup(replacing: .saveItem) {
                Button("Salva file") { workspace.save() }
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
        alert.messageText = pending ? "Ci sono proposte aperte" : "Modifiche non salvate"
        var consequences: [String] = []
        if unsaved { consequences.append("Le modifiche al file aperto andranno perse.") }
        if pending { consequences.append("Le proposte ancora in revisione verranno scartate.") }
        alert.informativeText = consequences.joined(separator: " ")
        alert.addButton(withTitle: "Annulla")
        alert.addButton(withTitle: "Esci comunque")
        return alert.runModal() == .alertSecondButtonReturn ? .terminateNow : .terminateCancel
    }
}
