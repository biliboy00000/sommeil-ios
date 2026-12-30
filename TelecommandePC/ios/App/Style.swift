import SwiftUI
import UIKit

enum Couleur {
    static let fond = Color(red: 0.063, green: 0.075, blue: 0.094)
    static let tuile = Color(red: 0.118, green: 0.129, blue: 0.157)
    static let relief = Color(red: 0.19, green: 0.21, blue: 0.25)
    static let texte = Color(red: 0.95, green: 0.94, blue: 0.92)
    static let doux = Color(red: 0.66, green: 0.70, blue: 0.72)
    static let ciel = Color(red: 0.56, green: 0.84, blue: 0.91)
    static let rouge = Color(red: 1, green: 0.32, blue: 0.32)
}

extension Color {
    init(hexa: String) {
        let v = UInt32(hexa.dropFirst(), radix: 16) ?? 0x1E2128
        self.init(red: Double(v >> 16 & 255) / 255, green: Double(v >> 8 & 255) / 255, blue: Double(v & 255) / 255)
    }
}

@MainActor enum Vibre {
    private static let leger = UIImpactFeedbackGenerator(style: .light), net = UIImpactFeedbackGenerator(style: .rigid)
    static func touche() { leger.impactOccurred() }
    static func clic() { net.impactOccurred(intensity: 0.8) }
    static func succes() { UINotificationFeedbackGenerator().notificationOccurred(.success) }
}

/// S'enfonce un peu sous le doigt, comme une vraie touche.
struct Enfonce: ButtonStyle {
    func makeBody(configuration c: Configuration) -> some View {
        c.label.scaleEffect(c.isPressed ? 0.94 : 1).brightness(c.isPressed ? 0.1 : 0)
            .animation(.easeOut(duration: 0.1), value: c.isPressed)
            .contentShape(Rectangle())
    }
}

/// Zone qui signale l'appui et le relâchement exacts (clic maintenu), même si le geste est interrompu.
struct ZoneAppui: UIViewRepresentable {
    let action: (Bool) -> Void

    final class Vue: UIView {
        var action: (Bool) -> Void = { _ in }
        private var tenu = false
        private func dire(_ v: Bool) { if tenu != v { tenu = v; action(v) } }
        override func touchesBegan(_ t: Set<UITouch>, with e: UIEvent?) { dire(true) }
        override func touchesEnded(_ t: Set<UITouch>, with e: UIEvent?) { dire(false) }
        override func touchesCancelled(_ t: Set<UITouch>, with e: UIEvent?) { dire(false) }
        override func willMove(toWindow w: UIWindow?) { if w == nil { dire(false) } }
    }

    func makeUIView(context: Context) -> Vue { let v = Vue(); v.action = action; return v }
    func updateUIView(_ v: Vue, context: Context) { v.action = action }
}

/// Touche qui se répète tant qu'on la garde enfoncée (volume, flèches).
struct Repetee<C: View>: View {
    let nom: String
    let action: () -> Void
    @ViewBuilder let contenu: (Bool) -> C
    @State private var tenue = false
    @State private var repetition: Task<Void, Never>?

    var body: some View {
        contenu(tenue)
            .overlay(ZoneAppui { appui in
                tenue = appui
                repetition?.cancel()
                guard appui else { return }
                Vibre.touche()
                action()
                repetition = Task {
                    try? await Task.sleep(for: .milliseconds(420))
                    while !Task.isCancelled { action(); try? await Task.sleep(for: .milliseconds(90)) }
                }
            })
            .accessibilityElement(children: .ignore)
            .accessibilityLabel(nom)
            .accessibilityAddTraits(.isButton)
            .accessibilityAction { action() }
    }
}

/// Défilement avec élan, traduit en crans de molette.
@MainActor final class Elan {
    var envoyer: (Double, Double) -> Void = { _, _ in }
    private var lien: CADisplayLink?
    private var vx = 0.0, vy = 0.0, rx = 0.0, ry = 0.0
    static let parPoint = 2.6

    func bouger(_ dx: Double, _ dy: Double) {
        rx += dx * Self.parPoint; ry += dy * Self.parPoint
        let x = rx.rounded(.towardZero), y = ry.rounded(.towardZero)
        guard x != 0 || y != 0 else { return }
        rx -= x; ry -= y
        envoyer(-x, y) // le contenu suit le doigt
    }

    func lancer(_ x: Double, _ y: Double) {
        arreter()
        guard hypot(x, y) > 120 else { return }
        vx = x; vy = y
        let l = CADisplayLink(target: Relais(self), selector: #selector(Relais.pas(_:)))
        l.add(to: .main, forMode: .common)
        lien = l
    }

    func arreter() { lien?.invalidate(); lien = nil }

    fileprivate func pas(_ dt: Double) {
        bouger(vx * dt, vy * dt)
        let f = exp(-3.2 * dt)
        vx *= f; vy *= f
        if hypot(vx, vy) < 25 { arreter() }
    }

    private final class Relais: NSObject {
        weak var e: Elan?
        init(_ e: Elan) { self.e = e }
        @objc func pas(_ l: CADisplayLink) {
            let dt = l.targetTimestamp - l.timestamp
            MainActor.assumeIsolated { if let e { e.pas(dt) } else { l.invalidate() } }
        }
    }
}
