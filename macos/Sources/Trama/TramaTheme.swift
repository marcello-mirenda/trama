import AppKit
import SwiftUI

enum TramaTheme {
    static let editorFont = bundledFont("IoskeleyMono-Regular", weight: .regular)
    static let font = Font(editorFont)
    static let emphasis = Font(bundledFont("IoskeleyMono-SemiBold", weight: .semibold))

    private static func bundledFont(_ name: String, weight: NSFont.Weight) -> NSFont {
        let size: CGFloat = 11
        // SwiftPM's generated accessor doesn't search Contents/Resources in the packaged app.
        let resources = Bundle.main.url(forResource: "Trama_Trama", withExtension: "bundle")
            .flatMap(Bundle.init(url:)) ?? .module
        guard let url = resources.url(forResource: name, withExtension: "ttf"),
              let provider = CGDataProvider(url: url as CFURL),
              let face = CGFont(provider) else {
            return .monospacedSystemFont(ofSize: size, weight: weight)
        }
        return CTFontCreateWithGraphicsFont(face, size, nil, nil) as NSFont
    }

    static let canvas = Color(red: 0.047, green: 0.067, blue: 0.071)
    static let sidebar = Color(red: 0.063, green: 0.090, blue: 0.094)
    static let panel = Color(red: 0.086, green: 0.118, blue: 0.125)
    static let raised = Color(red: 0.125, green: 0.173, blue: 0.180)
    static let border = Color(red: 0.204, green: 0.275, blue: 0.282)
    static let text = Color(red: 0.906, green: 0.949, blue: 0.937)
    static let muted = Color(red: 0.631, green: 0.710, blue: 0.706)
    static let accent = Color(nsColor: accentInk)
    static let selection = accent.opacity(0.18)
    static let warning = Color(red: 0.965, green: 0.749, blue: 0.435)
    static let success = Color(nsColor: additionInk)
    static let failure = Color(nsColor: removalInk)
    static let editor = Color(nsColor: editorBackground)

    static let editorBackground = NSColor(srgbRed: 0.035, green: 0.055, blue: 0.059, alpha: 1)
    static let editorInk = NSColor(srgbRed: 0.851, green: 0.918, blue: 0.902, alpha: 1)
    static let accentInk = NSColor(srgbRed: 0.412, green: 0.894, blue: 0.875, alpha: 1)
    static let additionInk = NSColor(srgbRed: 0.529, green: 0.859, blue: 0.569, alpha: 1)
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
        let shape = RoundedRectangle(cornerRadius: 4)
        configuration.label
            .font(TramaTheme.emphasis)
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
        let shape = RoundedRectangle(cornerRadius: 6)
        return padding(18)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(TramaTheme.panel, in: shape)
            .overlay { shape.strokeBorder(TramaTheme.border) }
    }
}
