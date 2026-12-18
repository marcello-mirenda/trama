import Foundation

struct ReviewComment: Identifiable, Codable {
    enum Status: String, Codable {
        case draft, sent, resolved
    }

    let id: UUID
    let revision: String
    let path: String
    let location: DiffLocation
    var text = ""
    var status = Status.draft

    init(revision: String, path: String, location: DiffLocation) {
        id = UUID()
        self.revision = revision
        self.path = path
        self.location = location
    }

    var reference: String { "\(path) · \(location.label)" }

    static let maxFeedbackBytes = 4096

    static func feedback(general: String, drafts: [ReviewComment]) -> String {
        let general = general.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !drafts.isEmpty else { return general }
        let notes = drafts.map { draft in
            let body = draft.text.replacingOccurrences(of: "\n", with: "\n  ")
            return "- \(String(reflecting: draft.path)) (\(draft.location.label))\n  \(body)"
        }
        let comments = "Diff comments:\n" + notes.joined(separator: "\n")
        return general.isEmpty ? comments : general + "\n\n" + comments
    }
}

enum DiffLocation: Hashable, Codable {
    enum Side: String, Codable {
        case base, proposed
    }

    struct Span: Hashable, Codable {
        let start: Int
        let count: Int

        var label: String {
            switch count {
            case 0: return "no lines"
            case 1: return "line \(start)"
            default: return "lines \(start)–\(start + (count - 1))"
            }
        }

        init?(range: Substring, prefix: Character) {
            guard range.first == prefix else { return nil }
            let parts = range.dropFirst().split(separator: ",", omittingEmptySubsequences: false)
            guard let first = parts.first, let start = Int(first), start >= 0 else { return nil }
            let count: Int
            switch parts.count {
            case 1: count = 1
            case 2:
                guard let length = Int(parts[1]), length >= 0 else { return nil }
                count = length
            default: return nil
            }
            guard count == 0 || (start > 0 && start <= Int.max - (count - 1)) else { return nil }
            self.start = start
            self.count = count
        }
    }

    case line(side: Side, number: Int)
    case hunk(base: Span, proposed: Span)

    var label: String {
        switch self {
        case let .line(side, number): "\(side.rawValue) line \(number)"
        case let .hunk(base, proposed): "block, base \(base.label), proposed \(proposed.label)"
        }
    }
}

struct ReviewDiffLine: Identifiable {
    enum Kind {
        case metadata, context, header, addition, removal
    }

    let id: Int
    let text: String
    var kind = Kind.metadata
    var base: Int?
    var proposed: Int?
    var location: DiffLocation?

    static func parse(_ patch: String) -> [Self] {
        var base: Cursor?
        var proposed: Cursor?
        var lines = patch.components(separatedBy: "\n")
        if lines.last == "" { lines.removeLast() }

        return lines.enumerated().map { index, text in
            var row = Self(id: index, text: text)
            if text.hasPrefix("@@ ") {
                let fields = text.split(separator: " ", maxSplits: 4)
                guard fields.count >= 4, fields[3] == "@@",
                      let oldSpan = DiffLocation.Span(range: fields[1], prefix: "-"),
                      let newSpan = DiffLocation.Span(range: fields[2], prefix: "+") else {
                    base = nil
                    proposed = nil
                    return row
                }
                base = Cursor(span: oldSpan)
                proposed = Cursor(span: newSpan)
                row.kind = .header
                row.location = .hunk(base: oldSpan, proposed: newSpan)
                return row
            }
            switch text.first {
            case " ":
                if base?.hasLines == true && proposed?.hasLines == true {
                    row.kind = .context
                    row.base = base?.take()
                    row.proposed = proposed?.take()
                }
            case "+":
                row.proposed = proposed?.take()
                if row.proposed != nil { row.kind = .addition }
            case "-":
                row.base = base?.take()
                if row.base != nil { row.kind = .removal }
            case "\\": break // Git's no-newline marker consumes neither side.
            default:
                base = nil
                proposed = nil
            }
            if let number = row.proposed { row.location = .line(side: .proposed, number: number) }
            else if let number = row.base { row.location = .line(side: .base, number: number) }
            return row
        }
    }

    private struct Cursor {
        let span: DiffLocation.Span
        private var offset = 0

        init(span: DiffLocation.Span) { self.span = span }

        var hasLines: Bool { offset < span.count }

        mutating func take() -> Int? {
            guard hasLines else { return nil }
            defer { offset += 1 }
            return span.start + offset
        }
    }
}
