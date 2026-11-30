import SwiftUI
import UIKit

/// One semantic hue: text on soft background, soft fill, border, solid fill.
struct Hue {
    let ink: Color, soft: Color, line: Color, vivid: Color
}

struct StatusColors {
    let bg: Color, fg: Color, dot: Color
}

private func dyn(_ light: UInt32, _ dark: UInt32) -> Color {
    Color(UIColor { $0.userInterfaceStyle == .dark ? UIColor(hex: dark) : UIColor(hex: light) })
}

extension UIColor {
    convenience init(hex: UInt32) {
        self.init(red: CGFloat((hex >> 16) & 0xFF) / 255, green: CGFloat((hex >> 8) & 0xFF) / 255, blue: CGFloat(hex & 0xFF) / 255, alpha: 1)
    }
}

extension Color {
    /// `#RRGGBB` or `#AARRGGBB` → Color (label colors from the API).
    init?(hexString: String?) {
        guard var h = hexString?.trimmingCharacters(in: .whitespaces) else { return nil }
        if h.hasPrefix("#") { h.removeFirst() }
        guard let v = UInt32(h, radix: 16), h.count == 6 || h.count == 8 else { return nil }
        self = Color(UIColor(hex: h.count == 8 ? v & 0xFFFFFF : v))
    }
}

private func sys(_ c: UIColor) -> Hue {
    let color = Color(c)
    return Hue(ink: color, soft: color.opacity(0.15), line: color.opacity(0.3), vivid: color)
}

/// Apple HIG semantic colors. Neutrals are the system's grouped-content colors (they
/// adapt to light/dark, Increase Contrast and vibrancy); the accent is the app tint
/// (AccentColor asset). Kinds and statuses use the standard system colors.
enum K {
    static let bg = Color(.systemGroupedBackground)
    static let surface = Color(.secondarySystemGroupedBackground)
    static let surfaceSunken = Color(.tertiarySystemGroupedBackground)
    static let border = Color(.separator)
    static let borderStrong = Color(.opaqueSeparator)
    static let ink = Color(.label)
    static let inkMuted = Color(.secondaryLabel)
    static let inkFaint = Color(.secondaryLabel)
    static let inkDisabled = Color(.tertiaryLabel)
    static var accent: Color { Color(Brand.accent) }
    static var onAccent: Color { Color(Brand.onAccent) }
    static var accentInk: Color { Color(Brand.accent) }
    static var accentSoft: Color { Color(Brand.accent).opacity(0.15) }
    static let danger = Color(.systemRed)
    static let dangerBg = Color(.systemRed).opacity(0.15)
    static let chart1 = Color(.systemBlue)

    static let blue = sys(.systemBlue)
    static let violet = sys(.systemPurple)
    static let pink = sys(.systemPink)
    static let rose = sys(.systemRed)
    static let orange = sys(.systemOrange)
    static let amber = Hue(ink: dyn(0x9A6700, 0xFFD60A), soft: Color(.systemYellow).opacity(0.18), line: Color(.systemYellow).opacity(0.35), vivid: Color(.systemYellow))
    static let green = sys(.systemGreen)
    static let teal = sys(.systemTeal)
    static let cyan = sys(.systemCyan)
    static let hues = [blue, violet, pink, rose, orange, amber, green, teal, cyan]

    static func status(_ s: TaskStatus?) -> StatusColors {
        let c: UIColor
        switch s {
        case .some(.todo): c = .systemBlue
        case .some(.inProgress): c = .systemOrange
        case .some(.review): c = .systemPurple
        case .some(.done): c = .systemGreen
        case .some(.canceled): c = .systemRed
        default: c = .systemGray
        }
        return StatusColors(bg: Color(c).opacity(0.15), fg: Color(c), dot: Color(c))
    }

    static func priority(_ level: Int?) -> Hue {
        switch level { case 0: return rose; case 1: return orange; case 2: return amber; default: return blue }
    }

    static func hue(for seed: String?) -> Hue {
        var h: Int32 = 0
        for u in (seed ?? "").unicodeScalars { h = h &* 31 &+ Int32(truncatingIfNeeded: u.value) }
        return hues[Int(h.magnitude) % hues.count]
    }

    static func notification(_ k: NotificationKind) -> Hue {
        switch k {
        case .task: return blue; case .comment: return cyan; case .approval: return violet; case .attendance: return teal
        case .member: return green; case .feedback: return pink; case .other: return blue
        }
    }

    static func module(_ s: ModuleStatus?) -> Hue {
        switch s { case .some(.inProgress): return amber; case .some(.done): return green; case .some(.released): return violet; default: return blue }
    }

    static func feedback(_ s: FeedbackStatus?) -> Hue {
        switch s?.rawValue {
        case "discussing": return cyan; case "acknowledged": return blue; case "in_progress": return amber
        case "resolved", "deployed": return green; case "canceled": return rose; default: return violet
        }
    }

    static func initiative(_ s: InitiativeStatus?) -> Hue {
        switch s?.rawValue { case "in_progress": return amber; case "accepted": return green; case "rejected": return rose; default: return blue }
    }

    static func quote(_ s: String?) -> Hue {
        switch s { case "sent": return blue; case "accepted": return green; case "rejected": return rose; case "expired", "cancelled": return amber; default: return violet }
    }

    static func approval(_ s: String?) -> Hue { s == "approved" ? green : s == "rejected" ? rose : amber }
}

extension Font {
    /// Monospaced digits for task codes, dates, hours and counts, scaled with Dynamic Type.
    static func mono(_ size: CGFloat = 12, _ weight: Font.Weight = .regular) -> Font {
        let style: Font.TextStyle = size <= 11 ? .caption2 : size <= 12 ? .caption : size <= 13 ? .footnote : size <= 15 ? .subheadline : size <= 17 ? .body : .title2
        return .system(style, design: .monospaced).weight(weight)
    }
}
