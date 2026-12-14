import AppKit
import SwiftUI

enum TramaTheme {
    static let canvas = Color(red: 0.051, green: 0.063, blue: 0.090)
    static let sidebar = Color(red: 0.068, green: 0.082, blue: 0.118)
    static let panel = Color(red: 0.098, green: 0.114, blue: 0.157)
    static let raised = Color(red: 0.133, green: 0.153, blue: 0.216)
    static let border = Color(red: 0.188, green: 0.216, blue: 0.290)
    static let text = Color(red: 0.925, green: 0.937, blue: 0.976)
    static let muted = Color(red: 0.647, green: 0.678, blue: 0.759)
    static let accent = Color(nsColor: accentInk)
    static let selection = accent.opacity(0.18)
    static let warning = Color(red: 0.965, green: 0.749, blue: 0.435)
    static let success = Color(nsColor: additionInk)
    static let failure = Color(nsColor: removalInk)
    static let editor = Color(nsColor: editorBackground)

    static let editorBackground = NSColor(srgbRed: 0.043, green: 0.051, blue: 0.075, alpha: 1)
    static let editorInk = NSColor(srgbRed: 0.878, green: 0.898, blue: 0.953, alpha: 1)
    static let accentInk = NSColor(srgbRed: 0.698, green: 0.722, blue: 0.996, alpha: 1)
    static let additionInk = NSColor(srgbRed: 0.475, green: 0.827, blue: 0.686, alpha: 1)
    static let removalInk = NSColor(srgbRed: 0.973, green: 0.573, blue: 0.635, alpha: 1)
}

struct TramaDivider: View {
    var body: some View {
        Rectangle()
            .fill(TramaTheme.border)
            .frame(height: 1)
            .accessibilityHidden(true)
    }
}

struct TramaButtonStyle: ButtonStyle {
    static let primary = TramaButtonStyle(prominent: true)
    static let secondary = TramaButtonStyle(prominent: false)

    private let prominent: Bool
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        let shape = RoundedRectangle(cornerRadius: 8)
        configuration.label
            .font(.callout.weight(.semibold))
            .padding(.horizontal, 12)
            .padding(.vertical, 7)
            .foregroundStyle(prominent && isEnabled ? TramaTheme.canvas : isEnabled ? TramaTheme.text : TramaTheme.muted)
            .background(prominent && isEnabled ? TramaTheme.accent : TramaTheme.raised, in: shape)
            .overlay { shape.strokeBorder(prominent && isEnabled ? .clear : TramaTheme.border) }
            .opacity(configuration.isPressed ? 0.8 : 1)
    }
}

extension View {
    func projectCard() -> some View {
        let shape = RoundedRectangle(cornerRadius: 14)
        return padding(18)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(TramaTheme.panel, in: shape)
            .overlay { shape.strokeBorder(TramaTheme.border) }
    }
}
