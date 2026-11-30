import SwiftUI
import UIKit

/// The accent color. Outside a workspace it is black (light) or white (dark); inside,
/// the workspace's brand color with lightness adjusted for WCAG AA contrast, as
/// web/lib/domain/brand.ts does. Neutrals stay the system's gray scale.
enum Brand {
    static let defaultHex = "#4F46E5"
    /// The current workspace's brand color, nil outside a workspace.
    nonisolated(unsafe) static var hex: String?

    static var accent: UIColor {
        UIColor { trait in
            let dark = trait.userInterfaceStyle == .dark
            guard let base = hex.flatMap(parse) else { return dark ? .white : UIColor(white: 0.07, alpha: 1) }
            return ensure(base, against: dark ? UIColor(white: 0.07, alpha: 1) : .white, min: 4.5)
        }
    }

    /// Text and icons drawn on the accent (white or near-black, whichever reads better).
    static var onAccent: UIColor {
        UIColor { trait in
            let a = accent.resolvedColor(with: trait)
            return contrast(a, .white) >= contrast(a, UIColor(white: 0.07, alpha: 1)) ? .white : UIColor(white: 0.07, alpha: 1)
        }
    }

    static func parse(_ s: String) -> UIColor? {
        var h = s.trimmingCharacters(in: .whitespaces)
        if h.hasPrefix("#") { h.removeFirst() }
        guard h.count == 6, let v = UInt32(h, radix: 16) else { return nil }
        return UIColor(hex: v)
    }

    private static func luminance(_ c: UIColor) -> CGFloat {
        var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
        c.getRed(&r, green: &g, blue: &b, alpha: &a)
        func f(_ v: CGFloat) -> CGFloat { v <= 0.03928 ? v / 12.92 : pow((v + 0.055) / 1.055, 2.4) }
        return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b)
    }

    private static func contrast(_ a: UIColor, _ b: UIColor) -> CGFloat {
        let la = luminance(a), lb = luminance(b)
        return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
    }

    /// Move brightness away from `bg` until `c` reaches `min` contrast against it.
    private static func ensure(_ c: UIColor, against bg: UIColor, min: CGFloat) -> UIColor {
        var h: CGFloat = 0, s: CGFloat = 0, l: CGFloat = 0, a: CGFloat = 0
        c.getHue(&h, saturation: &s, brightness: &l, alpha: &a)
        let darker = luminance(bg) > 0.4
        var cur = c
        for _ in 0..<100 where contrast(cur, bg) < min {
            if darker { l = Swift.max(0, l - 0.01) } else { l = Swift.min(1, l + 0.01); s = Swift.max(0, s - 0.005) }
            cur = UIColor(hue: h, saturation: s, brightness: l, alpha: 1)
        }
        return cur
    }
}
