import AppKit
import SwiftUI

enum TramaTheme {
    static let editorFont = bundledFont("IoskeleyMono-Regular", weight: .regular)
    static let font = Font.system(size: 12)
    static let emphasis = Font.system(size: 12, weight: .semibold)
    static let mono = Font(editorFont)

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

    // Resolve at draw time so native text views can retain their color objects.
    private static func adaptive(light: UInt32, black: UInt32) -> NSColor {
        NSColor(name: nil) { appearance in
            let rgb = appearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? black : light
            return NSColor(srgbRed: CGFloat(rgb >> 16) / 255,
                           green: CGFloat((rgb >> 8) & 0xff) / 255,
                           blue: CGFloat(rgb & 0xff) / 255,
                           alpha: 1)
        }
    }

    static let canvas = Color(nsColor: adaptive(light: 0xf4f8f8, black: 0x000000))
    static let sidebar = Color(nsColor: adaptive(light: 0xe9f0f0, black: 0x101718))
    static let panel = Color(nsColor: adaptive(light: 0xffffff, black: 0x161e20))
    static let raised = Color(nsColor: adaptive(light: 0xe0ebeb, black: 0x202c2e))
    static let border = Color(nsColor: adaptive(light: 0xb3c6c7, black: 0x344648))
    static let text = Color(nsColor: adaptive(light: 0x142728, black: 0xe7f2ef))
    static let muted = Color(nsColor: adaptive(light: 0x465e60, black: 0xa1b5b4))
    static let accent = Color(nsColor: accentInk)
    static let selection = accent.opacity(0.18)
    static let warning = Color(nsColor: adaptive(light: 0x804600, black: 0xf6bf6f))
    static let success = Color(nsColor: additionInk)
    static let failure = Color(nsColor: removalInk)
    static let editor = Color(nsColor: editorBackground)

    static let editorBackground = adaptive(light: 0xffffff, black: 0x000000)
    static let editorInk = adaptive(light: 0x193032, black: 0xd9eae6)
    static let accentInk = adaptive(light: 0x006260, black: 0x69e4df)
    static let additionInk = adaptive(light: 0x18632d, black: 0x87db91)
    static let removalInk = adaptive(light: 0xa32340, black: 0xf892a2)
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
