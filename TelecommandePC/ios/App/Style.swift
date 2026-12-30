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
    enum Force: Int, CaseIterable { case aucune, legere, normale, forte }
    static var force: Force { Force(rawValue: UserDefaults.standard.object(forKey: "vibration") as? Int ?? 2) ?? .normale }

    private static let doux = UIImpactFeedbackGenerator(style: .light), moyen = UIImpactFeedbackGenerator(style: .medium)
    private static let lourd = UIImpactFeedbackGenerator(style: .heavy), net = UIImpactFeedbackGenerator(style: .rigid)
    private static let cran = UISelectionFeedbackGenerator()
    private static var derniere = 0.0

    private static func jouer(_ g: UIImpactFeedbackGenerator, _ i: CGFloat) {
        derniere = CACurrentMediaTime()
        g.impactOccurred(intensity: i)
        g.prepare() // garde le moteur prêt : la vibration suivante part sans retard
    }

    /// Une touche qui s'enfonce.
    static func touche() {
        switch force {
        case .aucune: break
        case .legere: jouer(doux, 0.8)
        case .normale: jouer(moyen, 1)
        case .forte: jouer(lourd, 1)
        }
    }

    /// Un clic de souris, plus sec.
    static func clic() { if force != .aucune { jouer(net, force == .legere ? 0.55 : force == .normale ? 0.85 : 1) } }

    /// Un cran, pendant une répétition.
    static func tic() { if force != .aucune { cran.selectionChanged() } }

    /// Dans l'action d'un bouton : rattrape un appui trop bref pour avoir vibré à l'enfoncement.
    static func action() { if CACurrentMediaTime() - derniere > 0.6 { touche() } }

    static func succes() { if force != .aucune { UINotificationFeedbackGenerator().notificationOccurred(.success) } }
    static func preparer() { for g in [doux, moyen, lourd, net] { g.prepare() } }
}

/// S'enfonce un peu sous le doigt et vibre dès l'appui, comme une vraie touche.
struct Enfonce: ButtonStyle {
    func makeBody(configuration c: Configuration) -> some View {
        c.label.scaleEffect(c.isPressed ? 0.94 : 1).brightness(c.isPressed ? 0.1 : 0)
            .animation(.easeOut(duration: 0.1), value: c.isPressed)
            .contentShape(Rectangle())
            .onChange(of: c.isPressed) { _, p in if p { Vibre.touche() } }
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
                    while !Task.isCancelled { Vibre.tic(); action(); try? await Task.sleep(for: .milliseconds(90)) }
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
