import Foundation

struct GoalInfo: Decodable, Identifiable {
    enum State: String, Decodable {
        case running, review, queued, accepted, discarded, interrupted

        var isOpen: Bool { self == .running || self == .review }

        var label: String {
            switch self {
            case .running: "In esecuzione"
            case .review: "In revisione"
            case .queued: "Da integrare"
            case .accepted: "Integrato"
            case .discarded: "Scartato"
            case .interrupted: "Interrotto"
            }
        }

        var icon: String {
            switch self {
            case .running: "ellipsis.circle"
            case .review: "doc.text.magnifyingglass"
            case .queued: "arrow.triangle.branch"
            case .accepted: "checkmark.circle"
            case .discarded: "trash"
            case .interrupted: "pause.circle"
            }
        }
    }

    let id: String
    let projectId: String
    let agentId: String?
    let prompt: String
    let branch: String
    let baseCommit: String
    let state: State
    let outcome: String
    let summary: String
    let commit: String?
    let proposalBranch: String?
    let mergeCommit: String?
    let warning: String?
    let createdAt: Int64
    let updatedAt: Int64
    var revision: String?
    var files: [TaskFile]?
    let verification: Verification?
    let activity: [GoalActivity]?
    let stopRequested: Bool?

    var date: Date { Date(timeIntervalSince1970: Double(createdAt) / 1000) }
    var agentName: String { agentId == "codex" ? "Codex" : "Dimostrativo" }
}

struct AgentOption: Decodable, Identifiable {
    let id: String
    let name: String
    let available: Bool
    let message: String?
}

struct GoalActivity: Decodable, Identifiable {
    let id: Int
    let time: Int64
    let kind: String
    let message: String

    var date: Date { Date(timeIntervalSince1970: Double(time) / 1000) }

    var icon: String {
        switch kind {
        case "message": "text.bubble"
        case "file": "doc.text"
        case "command": "terminal"
        case "error": "exclamationmark.triangle"
        default: "circle.dotted"
        }
    }
}

struct Verification: Decodable {
    enum Status: String, Decodable {
        case passed, failed, timedOut, interrupted

        var label: String {
            switch self {
            case .passed: "Superati"
            case .failed: "Falliti"
            case .timedOut: "Tempo scaduto"
            case .interrupted: "Interrotti"
            }
        }
    }

    let command: String
    let revision: String
    let status: Status
    let exitCode: Int?
    let output: String?
    let truncated: Bool?
    let finishedAt: Int64

    var date: Date { Date(timeIntervalSince1970: Double(finishedAt) / 1000) }
}

struct TaskFile: Decodable, Identifiable {
    let path: String
    let status: String
    var id: String { path }
    var statusLabel: String { diffStatusLabel(status) }
}

struct Proposal: Decodable {
    let revision: String
    let files: [ChangedFile]
}

struct ChangedFile: Decodable, Identifiable {
    let path: String
    let status: String
    let patch: String
    var id: String { path }

    var statusLabel: String { diffStatusLabel(status) }
}

private func diffStatusLabel(_ status: String) -> String {
    switch status {
    case "A": "Aggiunto"
    case "M": "Modificato"
    case "D": "Eliminato"
    case "T": "Tipo cambiato"
    default: status
    }
}
