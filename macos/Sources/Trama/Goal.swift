import Foundation

struct ReviewRound: Decodable {
    let summary: String
    let feedback: String
}

struct GoalInfo: Decodable, Identifiable {
    enum State: String, Decodable {
        case running, review, queued, accepted, discarded, interrupted

        var isOpen: Bool { self == .running || self == .review }

        var label: String {
            switch self {
            case .running: "Running"
            case .review: "In review"
            case .queued: "Ready to merge"
            case .accepted: "Merged"
            case .discarded: "Discarded"
            case .interrupted: "Interrupted"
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
    let skillId: String?
    let prompt: String
    let clarifications: [Clarification]?
    let branch: String
    let baseCommit: String
    let worktreePath: String?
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
    var localCommands: LocalCommands?
    let feedback: [ReviewRound]?
    let previewURL: URL?
    let build: Verification?
    let verification: Verification?
    let activity: [GoalActivity]?
    let liveActivity: String?
    let stopRequested: Bool?

    var needsMonitoring: Bool { state == .running || (state == .review && previewURL?.isFileURL == false) }

    var statusLabel: String {
        if state == .running && stopRequested == true { return "Stopping" }
        if state == .review && outcome == "interrupted" { return "Stopped" }
        if state == .review && outcome == "failed" { return "Failed" }
        return state.label
    }

    var statusIcon: String {
        if state == .review && outcome == "interrupted" { return "pause.circle" }
        if state == .review && outcome == "failed" { return "exclamationmark.circle" }
        return state.icon
    }

    var date: Date { Date(timeIntervalSince1970: Double(createdAt) / 1000) }
    var agentName: String {
        switch agentId {
        case "codex": "Codex"
        case "claude": "Claude Code"
        default: "Demo"
        }
    }
    var skillName: String? { agentId == "codex" && skillId == "review-go-changes" ? "Review Go Changes" : skillId }
}

struct Clarification: Codable {
    static let maxAnswerBytes = 4096

    let question: String
    let answer: String
}

struct AgentOption: Decodable, Identifiable {
    let id: String
    let name: String
    let available: Bool
    let message: String?
    let skills: [SkillOption]?
}

struct SkillOption: Decodable, Equatable, Identifiable {
    let id: String
    let name: String
}

struct GoalActivity: Decodable, Identifiable, Equatable {
    enum State: String, Decodable {
        case running, succeeded, failed, finished, interrupted, unknown

        var label: String {
            switch self {
            case .running: "In progress"
            case .succeeded: "Succeeded"
            case .failed: "Failed"
            case .finished: "Finished"
            case .interrupted: "Interrupted"
            case .unknown: "Result unavailable"
            }
        }
    }

    let id: Int
    let time: Int64
    let kind: String
    let message: String
    let detail: String?
    let state: State?
    let exitCode: Int?
    let finishedAt: Int64?

    var date: Date { Date(timeIntervalSince1970: Double(time) / 1000) }
    var duration: Duration? {
        guard let finishedAt, finishedAt - time >= 1000 else { return nil }
        return .milliseconds(finishedAt - time)
    }

    var failed: Bool {
        if state == .failed || kind == "error" { return true }
        guard state == nil, kind == "command", message.hasSuffix("."),
              let code = message.dropLast().split(separator: " ").last.flatMap({ Int($0) }) else { return false }
        return code != 0
    }

    var icon: String {
        switch kind {
        case "message": "text.bubble"
        case "file": "doc.text"
        case "inspect": "magnifyingglass"
        case "command": "terminal"
        case "check": "testtube.2"
        case "subagent": "person.crop.circle"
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
            case .passed: "Passed"
            case .failed: "Failed"
            case .timedOut: "Timed out"
            case .interrupted: "Interrupted"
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
    let previewCommand: String?
    let localCommands: LocalCommands?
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
    case "A": "Added"
    case "M": "Modified"
    case "D": "Deleted"
    case "T": "Type changed"
    default: status
    }
}
