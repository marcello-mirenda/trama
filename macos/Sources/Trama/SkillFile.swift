struct SkillFile: Identifiable {
    enum Provider: String, CaseIterable {
        case codex = ".agents"
        case claude = ".claude"

        var title: String {
            switch self {
            case .codex: "Codex"
            case .claude: "Claude Code"
            }
        }
    }

    let path: String
    let provider: Provider
    let name: String
    let scope: String

    var id: String { path }

    init?(path: String) {
        guard path.hasSuffix("/SKILL.md") else { return nil }
        let components = path.split(separator: "/")
        let entry = Array(components.suffix(4))
        guard entry.count == 4, entry[1] == "skills", entry[3] == "SKILL.md",
              let provider = Provider(rawValue: String(entry[0])) else { return nil }
        self.path = path
        self.provider = provider
        name = String(entry[2])
        scope = components.dropLast(4).joined(separator: "/")
    }
}
