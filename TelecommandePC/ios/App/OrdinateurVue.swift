import ImageIO
import SwiftUI
import UIKit

/// Reçoit les images de l'écran du PC.
@MainActor final class FluxEcran: ObservableObject {
    @Published private(set) var recue = false
    @Published private(set) var verrouille = false
    weak var surface: SurfaceEcran?
    private var tache: Task<Void, Never>?
    private var ws: URLSessionWebSocketTask?
    private var vue: [String: Any] = [:]

    func demarrer(_ l: Liaison) {
        guard tache == nil else { return }
        tache = Task { [weak self] in
            while !Task.isCancelled {
                if let r = l.demande("/ecran"), l.etat == .connectee {
                    let (s, _) = Liaison.session(l.appairage?.empreinte)
                    let t = s.webSocketTask(with: r)
                    t.maximumMessageSize = 16 << 20
                    t.resume()
                    self?.ouvrir(t)
                    while let m = try? await t.receive() {
                        guard let self else { break }
                        await self.traiter(m, t)
                    }
                    s.invalidateAndCancel()
                }
                try? await Task.sleep(for: .milliseconds(500))
            }
        }
    }

    func arreter() { tache?.cancel(); tache = nil; ws?.cancel(with: .goingAway, reason: nil); ws = nil }

    private func ouvrir(_ t: URLSessionWebSocketTask) { ws = t; envoyer(vue, t) }

    private func envoyer(_ m: [String: Any], _ t: URLSessionWebSocketTask?) {
        guard !m.isEmpty, let d = try? JSONSerialization.data(withJSONObject: m), let s = String(data: d, encoding: .utf8) else { return }
        t?.send(.string(s)) { _ in }
    }

    func regarder(_ z: CGRect, pixels: Int) {
        vue = ["t": "vue", "x": Double(z.minX), "y": Double(z.minY), "l": Double(z.width), "h": Double(z.height), "px": pixels]
        envoyer(vue, ws)
    }

    private func traiter(_ m: URLSessionWebSocketTask.Message, _ t: URLSessionWebSocketTask) async {
        switch m {
        case .string: verrouille = true
        case .data(let d):
            let image = await Self.decoder(d)
            envoyer(["t": "recu"], t)
            guard let (typ, zone, i) = image else { return }
            verrouille = false
            if !recue { recue = true }
            surface?.afficher(i, typ: typ, zone: zone)
        @unknown default: break
        }
    }

    private nonisolated static func decoder(_ d: Data) async -> (UInt8, CGRect, CGImage)? {
        guard d.count > 9 else { return nil }
        let o = [UInt8](d.prefix(9))
        func n(_ i: Int) -> CGFloat { CGFloat(Int(o[i]) << 8 | Int(o[i + 1])) / 65535 }
        guard let s = CGImageSourceCreateWithData(d.dropFirst(9) as CFData, nil),
              let i = CGImageSourceCreateImageAtIndex(s, 0, [kCGImageSourceShouldCacheImmediately: true] as CFDictionary) else { return nil }
        return (o[0], CGRect(x: n(1), y: n(3), width: n(5), height: n(7)), i)
    }
}

/// L'écran du PC : toucher pour cliquer, pincer pour zoomer, glisser pour défiler ou se déplacer.
final class SurfaceEcran: UIView, UIGestureRecognizerDelegate {
    weak var liaison: Liaison?
    var regarder: (CGRect, Int) -> Void = { _, _ in }
    var rapport: CGFloat = 16 / 9 { didSet { if rapport != oldValue { setNeedsLayout() } } }

    private let contenu = CALayer(), detail = CALayer()
    private var zoom: CGFloat = 1, decalage = CGPoint.zero // décalage du centre de l'image
    private var taille = CGSize.zero
    private let elan = Elan()
    private var debutLong = CGPoint.zero, glisse = false
    private var dernierClic = (t: 0.0, p: CGPoint.zero)
    private var envoiPrevu = false

    override init(frame: CGRect) {
        super.init(frame: frame)
        backgroundColor = .black
        clipsToBounds = true
        contenu.contentsGravity = .resize; detail.contentsGravity = .resize
        contenu.minificationFilter = .trilinear
        layer.addSublayer(contenu); contenu.addSublayer(detail)
        elan.envoyer = { [weak self] x, y in self?.liaison?.molette(x, y) }
        let toucher = UITapGestureRecognizer(target: self, action: #selector(toucher(_:)))
        let long = UILongPressGestureRecognizer(target: self, action: #selector(long(_:)))
        long.minimumPressDuration = 0.35
        let pan1 = UIPanGestureRecognizer(target: self, action: #selector(pan(_:)))
        pan1.maximumNumberOfTouches = 1
        let pan2 = UIPanGestureRecognizer(target: self, action: #selector(defiler(_:)))
        pan2.minimumNumberOfTouches = 2; pan2.maximumNumberOfTouches = 2
        let pince = UIPinchGestureRecognizer(target: self, action: #selector(pincer(_:)))
        for g in [toucher, long, pan1, pan2, pince] { addGestureRecognizer(g) }
        isAccessibilityElement = true
        accessibilityLabel = "Écran du PC"
        accessibilityTraits = .allowsDirectInteraction
    }

    required init?(coder: NSCoder) { fatalError() }

    override func layoutSubviews() {
        super.layoutSubviews()
        let l = min(bounds.width, bounds.height * rapport)
        taille = CGSize(width: l, height: l / rapport)
        placer()
    }

    private func placer() {
        guard taille.width > 0 else { return }
        let t = CGSize(width: taille.width * zoom, height: taille.height * zoom)
        let mx = max(0, (t.width - bounds.width) / 2), my = max(0, (t.height - bounds.height) / 2)
        decalage.x = max(-mx, min(mx, decalage.x)); decalage.y = max(-my, min(my, decalage.y))
        CATransaction.begin(); CATransaction.setDisableActions(true)
        let ancienne = contenu.bounds.size
        contenu.frame = CGRect(x: bounds.midX - t.width / 2 + decalage.x, y: bounds.midY - t.height / 2 + decalage.y, width: t.width, height: t.height)
        if ancienne.width > 0 { // le détail suit l'image
            let k = t.width / ancienne.width
            detail.frame = CGRect(x: detail.frame.minX * k, y: detail.frame.minY * k, width: detail.frame.width * k, height: detail.frame.height * k)
        }
        CATransaction.commit()
        prevenir()
    }

    /// Dit au PC quelle partie est visible, au plus dix fois par seconde.
    private func prevenir() {
        guard !envoiPrevu else { return }
        envoiPrevu = true
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) { [weak self] in
            guard let self else { return }
            envoiPrevu = false
            let c = contenu.frame, v = c.intersection(bounds)
            guard !v.isNull, c.width > 0 else { return }
            let z = zoom < 1.02 ? CGRect(x: 0, y: 0, width: 1, height: 1)
                : CGRect(x: (v.minX - c.minX) / c.width, y: (v.minY - c.minY) / c.height, width: v.width / c.width, height: v.height / c.height)
            regarder(z, Int(v.width * (window?.screen.scale ?? 3)))
        }
    }

    func afficher(_ i: CGImage, typ: UInt8, zone: CGRect) {
        CATransaction.begin(); CATransaction.setDisableActions(true)
        if typ == 0 {
            contenu.contents = i
            if zoom < 1.02 { detail.contents = nil }
        } else {
            detail.frame = CGRect(x: zone.minX * contenu.bounds.width, y: zone.minY * contenu.bounds.height, width: zone.width * contenu.bounds.width, height: zone.height * contenu.bounds.height)
            detail.contents = i
        }
        CATransaction.commit()
    }

    /// Rend visible le champ où l'on écrit, assez gros pour être lu au-dessus du clavier.
    func montrer(_ z: CGRect) {
        guard taille.width > 0 else { return }
        layoutIfNeeded()
        let voulu = max(zoom, min(3, bounds.width / max(1, taille.width) * (bounds.height < 260 ? 1.8 : 1.5)))
        zoom = voulu
        decalage = CGPoint(x: (0.5 - z.midX) * taille.width * zoom, y: (0.5 - z.midY) * taille.height * zoom)
        placer()
    }

    func toutVoir() { zoom = 1; decalage = .zero; placer() }

    private func point(_ p: CGPoint) -> CGPoint? {
        let c = contenu.frame
        guard c.width > 0, c.insetBy(dx: -8, dy: -8).contains(p) else { return nil }
        return CGPoint(x: max(0, min(1, (p.x - c.minX) / c.width)), y: max(0, min(1, (p.y - c.minY) / c.height)))
    }

    @objc private func toucher(_ g: UITapGestureRecognizer) {
        elan.arreter()
        var l = g.location(in: self)
        let t = CACurrentMediaTime()
        // Deux touchers rapprochés doivent tomber sur le même pixel pour que Windows y voie un double-clic.
        if t - dernierClic.t < 0.45, hypot(l.x - dernierClic.p.x, l.y - dernierClic.p.y) < 26 { l = dernierClic.p }
        dernierClic = (t, l)
        guard let p = point(l) else { return }
        Vibre.touche()
        liaison?.clic("gauche", a: p)
    }

    /// Appui long : clic droit si le doigt ne bouge pas, sinon glisser (déplacer une fenêtre, sélectionner).
    @objc private func long(_ g: UILongPressGestureRecognizer) {
        let l = g.location(in: self)
        switch g.state {
        case .began: debutLong = l; glisse = false; Vibre.clic()
        case .changed:
            if !glisse, hypot(l.x - debutLong.x, l.y - debutLong.y) > 9, let p = point(debutLong) { glisse = true; liaison?.bouton("gauche", true, a: p) }
            if glisse, let p = point(l) { liaison?.viser(p) }
        case .ended:
            if glisse { liaison?.bouton("gauche", false, a: point(l)) } else if let p = point(debutLong) { liaison?.clic("droit", a: p) }
            glisse = false
        case .cancelled, .failed:
            if glisse { liaison?.bouton("gauche", false) }
            glisse = false
        default: break
        }
    }

    @objc private func pan(_ g: UIPanGestureRecognizer) {
        guard zoom > 1.02 else { defiler(g); return }
        let t = g.translation(in: self)
        g.setTranslation(.zero, in: self)
        decalage.x += t.x; decalage.y += t.y
        placer()
    }

    @objc private func defiler(_ g: UIPanGestureRecognizer) {
        let t = g.translation(in: self), v = g.velocity(in: self)
        g.setTranslation(.zero, in: self)
        switch g.state {
        case .began: elan.arreter(); if let p = point(g.location(in: self)) { liaison?.viser(p) }
        case .changed: elan.bouger(t.x, t.y)
        case .ended: elan.lancer(v.x, v.y)
        default: break
        }
    }

    @objc private func pincer(_ g: UIPinchGestureRecognizer) {
        guard g.state == .changed || g.state == .ended else { return }
        let c = g.location(in: self), n = max(1, min(6, zoom * g.scale)), k = n / zoom
        g.scale = 1
        // le point entre les doigts reste sous les doigts
        let dx = c.x - bounds.midX - decalage.x, dy = c.y - bounds.midY - decalage.y
        decalage.x -= dx * (k - 1); decalage.y -= dy * (k - 1)
        zoom = n
        placer()
    }
}

/// Pavé tactile : un doigt déplace la souris, deux doigts font défiler.
final class PaveTactile: UIView {
    weak var liaison: Liaison?
    var vitesse = 1.4
    private let elan = Elan()
    private var rx = 0.0, ry = 0.0, avant = CGPoint.zero

    override init(frame: CGRect) {
        super.init(frame: frame)
        elan.envoyer = { [weak self] x, y in self?.liaison?.molette(x, y) }
        let t1 = UITapGestureRecognizer(target: self, action: #selector(clic))
        let t2 = UITapGestureRecognizer(target: self, action: #selector(clicDroit)); t2.numberOfTouchesRequired = 2
        let p1 = UIPanGestureRecognizer(target: self, action: #selector(bouger(_:))); p1.maximumNumberOfTouches = 1
        let p2 = UIPanGestureRecognizer(target: self, action: #selector(defiler(_:))); p2.minimumNumberOfTouches = 2
        let l = UILongPressGestureRecognizer(target: self, action: #selector(long(_:))); l.minimumPressDuration = 0.35
        for g in [t1, t2, p1, p2, l] { addGestureRecognizer(g) }
        isMultipleTouchEnabled = true
        isAccessibilityElement = true
        accessibilityLabel = "Pavé tactile"
        accessibilityTraits = .allowsDirectInteraction
    }

    required init?(coder: NSCoder) { fatalError() }

    private func deplacer(_ x: CGFloat, _ y: CGFloat) {
        let f = vitesse * (1 + min(hypot(x, y), 40) / 14) // précis en petit, rapide en grand
        rx += x * f; ry += y * f
        let i = rx.rounded(.towardZero), j = ry.rounded(.towardZero)
        guard i != 0 || j != 0 else { return }
        rx -= i; ry -= j
        liaison?.envoyer(["t": "bouger", "dx": Double(i), "dy": Double(j)])
    }

    @objc private func clic() { elan.arreter(); Vibre.touche(); liaison?.clic() }
    @objc private func clicDroit() { Vibre.clic(); liaison?.clic("droit") }
    @objc private func bouger(_ g: UIPanGestureRecognizer) {
        if g.state == .began { elan.arreter() }
        let t = g.translation(in: self); g.setTranslation(.zero, in: self)
        if g.state == .changed { deplacer(t.x, t.y) }
    }
    @objc private func defiler(_ g: UIPanGestureRecognizer) {
        let t = g.translation(in: self), v = g.velocity(in: self); g.setTranslation(.zero, in: self)
        if g.state == .began { elan.arreter() } else if g.state == .changed { elan.bouger(t.x, t.y) } else if g.state == .ended { elan.lancer(v.x, v.y) }
    }
    @objc private func long(_ g: UILongPressGestureRecognizer) {
        let p = g.location(in: self)
        switch g.state {
        case .began: avant = p; Vibre.clic(); liaison?.bouton("gauche", true)
        case .changed: deplacer(p.x - avant.x, p.y - avant.y); avant = p
        case .ended, .cancelled, .failed: liaison?.bouton("gauche", false)
        default: break
        }
    }
}

private struct Surface: UIViewRepresentable {
    let liaison: Liaison
    let flux: FluxEcran
    let rapport: CGFloat
    func makeUIView(context: Context) -> SurfaceEcran {
        let s = SurfaceEcran()
        s.liaison = liaison
        s.regarder = { [weak flux] z, p in flux?.regarder(z, pixels: p) }
        flux.surface = s
        return s
    }
    func updateUIView(_ s: SurfaceEcran, context: Context) { s.rapport = rapport }
}

private struct Pave: UIViewRepresentable {
    let liaison: Liaison
    let vitesse: Double
    func makeUIView(context: Context) -> PaveTactile { let p = PaveTactile(); p.liaison = liaison; return p }
    func updateUIView(_ p: PaveTactile, context: Context) { p.vitesse = vitesse }
}

struct OrdinateurVue: View {
    @EnvironmentObject private var liaison: Liaison
    @Environment(\.dismiss) private var fermer
    @StateObject private var flux = FluxEcran()
    @AppStorage("vitesse") private var vitesse = 1.4
    @AppStorage("clavierAuto") private var clavierAuto = true
    @State private var clavier = false
    @State private var barre = true
    @State private var gauche = false
    @State private var droit = false

    private var rapport: CGFloat { liaison.choisi.map { CGFloat($0.l) / CGFloat(max(1, $0.h)) } ?? 16 / 9 }

    var body: some View {
        GeometryReader { g in
            let paysage = g.size.width > g.size.height && !(clavier && g.size.width < 500)
            // Une seule disposition, pour garder la même image quand le téléphone tourne ou que le clavier s'ouvre.
            VStack(spacing: 10) {
                Surface(liaison: liaison, flux: flux, rapport: rapport)
                    .frame(height: paysage || clavier ? nil : min(g.size.width / rapport, g.size.height * 0.5))
                    .overlay { etat }
                    .overlay(alignment: .topTrailing) { if paysage { outilsPaysage } }
                if !paysage && !clavier { bas }
            }
        }
        .background(Color.black.ignoresSafeArea())
        .background(Clavier(ouvert: $clavier, liaison: liaison).frame(width: 1, height: 1))
        .buttonStyle(Enfonce())
        .persistentSystemOverlays(.hidden)
        .statusBarHidden()
        .onAppear {
            Delegue.orientations = .allButUpsideDown
            UIApplication.shared.isIdleTimerDisabled = true
            flux.demarrer(liaison)
        }
        .onDisappear {
            Delegue.orientations = .portrait
            UIApplication.shared.isIdleTimerDisabled = false
            flux.arreter()
        }
        .onChange(of: liaison.saisie) { _, s in
            guard clavierAuto else { return }
            clavier = s.actif
            if s.actif, s.zone.width > 0 {
                Task { try? await Task.sleep(for: .milliseconds(450)); flux.surface?.montrer(s.zone) }
            }
        }
        .onChange(of: clavier) { _, c in if !c { flux.surface?.toutVoir() } }
        .onChange(of: liaison.etat) { _, e in if e == .injoignable { fermer() } }
    }

    @ViewBuilder private var etat: some View {
        if flux.verrouille {
            message("Le PC est verrouillé", "Windows interdit de l'afficher et de le piloter tant que la session n'est pas ouverte sur le PC.")
        } else if !flux.recue { ProgressView().controlSize(.large).allowsHitTesting(false) }
    }

    private func message(_ t: String, _ s: String) -> some View {
        VStack(spacing: 6) { Text(t).font(.headline); Text(s).font(.subheadline).foregroundStyle(Couleur.doux) }
            .multilineTextAlignment(.center).padding(24).frame(maxWidth: .infinity, maxHeight: .infinity).background(.black.opacity(0.8))
    }

    // MARK: Portrait : pavé tactile sous l'image

    private var bas: some View {
        VStack(spacing: 10) {
            Pave(liaison: liaison, vitesse: vitesse)
                .background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 28, style: .continuous))
                .overlay(alignment: .bottom) {
                    Text("Deux doigts : défiler, ou clic droit. Appui long : glisser.").font(.caption).foregroundStyle(Couleur.doux.opacity(0.8)).padding(12).allowsHitTesting(false)
                }
            HStack(spacing: 10) {
                clicVue("Clic", gauche).overlay(ZoneAppui { gauche = $0; if $0 { Vibre.clic() }; liaison.bouton("gauche", $0) })
                clicVue("Clic droit", droit).overlay(ZoneAppui { droit = $0; if $0 { Vibre.clic() }; liaison.bouton("droit", $0) })
            }
            .frame(height: 62)
            HStack(spacing: 10) {
                outil("xmark", "Fermer") { fermer() }
                outil("keyboard", "Clavier") { clavier = true }
                outil("square.on.square", "Changer de fenêtre") { liaison.touches(["win", "tab"]) }
                outil("menubar.dock.rectangle", "Bureau") { liaison.touches(["win", "d"]) }
                if liaison.ecrans.count > 1 { outil("rectangle.2.swap", "Écran suivant") { ecranSuivant() } }
            }
            .frame(height: 54)
        }
        .padding(.horizontal, 12)
        .padding(.bottom, 6)
    }

    private func clicVue(_ t: String, _ tenu: Bool) -> some View {
        RoundedRectangle(cornerRadius: 20, style: .continuous).fill(tenu ? Couleur.ciel : Couleur.tuile)
            .overlay(Text(t).font(.subheadline.weight(.semibold)).foregroundStyle(tenu ? .black : Couleur.texte))
    }

    private func outil(_ i: String, _ nom: String, _ f: @escaping () -> Void) -> some View {
        Button { Vibre.action(); f() } label: {
            Image(systemName: i).font(.system(size: 18, weight: .semibold)).frame(maxWidth: .infinity, maxHeight: .infinity)
                .background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
        }
        .accessibilityLabel(nom)
    }

    private func ecranSuivant() {
        guard let i = liaison.ecrans.firstIndex(where: { $0.id == liaison.ecran }) else { return }
        liaison.envoyer(["t": "choisir_ecran", "id": liaison.ecrans[(i + 1) % liaison.ecrans.count].id])
    }

    // MARK: Paysage : image en plein écran, barre repliable

    private var outilsPaysage: some View {
        VStack(spacing: 4) {
            rond(barre ? "chevron.right" : "ellipsis", barre ? "Replier" : "Outils") { withAnimation(.snappy) { barre.toggle() } }
            if barre && !clavier {
                rond("keyboard", "Clavier") { clavier = true }
                rond("square.on.square", "Changer de fenêtre") { liaison.touches(["win", "tab"]) }
                rond("playpause.fill", "Lecture ou pause") { liaison.touche("lecture") }
                if liaison.ecrans.count > 1 { rond("rectangle.2.swap", "Écran suivant") { ecranSuivant() } }
                rond("xmark", "Fermer") { fermer() }
            }
        }
        .padding(4)
        .background(.black.opacity(0.62), in: RoundedRectangle(cornerRadius: 26, style: .continuous))
        .padding(8)
    }

    private func rond(_ i: String, _ nom: String, _ f: @escaping () -> Void) -> some View {
        Button { Vibre.action(); f() } label: { Image(systemName: i).font(.system(size: 17, weight: .semibold)).frame(width: 44, height: 44) }
            .accessibilityLabel(nom)
    }
}
