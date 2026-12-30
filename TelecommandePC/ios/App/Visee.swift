import CoreMotion
import SwiftUI

/// Direction visée par le haut du téléphone, en radians.
struct Direction: Equatable { var lacet: Double; var hauteur: Double }

func ecartAngle(_ a: Double, _ b: Double) -> Double { atan2(sin(a - b), cos(a - b)) }

/// Passe de la direction visée à un point de l'écran (0 à 1), comme un faisceau qui touche le mur.
struct Visee {
    var centre = Direction(lacet: 0, hauteur: 0)
    /// Tangente du demi-angle occupé par l'écran. Sans calibration : écran de télé vu de quelques mètres.
    var demiL = tan(14 * Double.pi / 180)
    var demiH = -tan(8 * Double.pi / 180)
    static let bord = 0.1       // les repères de calibration sont à 10 % des bords
    static let debord = 0.12    // au-delà, l'écran « suit » la visée : corrige la dérive en poussant contre un bord

    /// Rend faux si les deux directions sont trop proches pour être crédibles.
    mutating func calibrer(hautGauche a: Direction, basDroite b: Direction) -> Bool {
        let dl = ecartAngle(b.lacet, a.lacet), dh = b.hauteur - a.hauteur
        guard abs(dl) > 0.06, abs(dl) < 2, abs(dh) > 0.03, abs(dh) < 1.6 else { return false }
        centre = Direction(lacet: a.lacet + dl / 2, hauteur: a.hauteur + dh / 2)
        let part = 1 - 2 * Self.bord
        demiL = tan(dl / 2) / part
        demiH = tan(dh / 2) / part
        return true
    }

    mutating func point(_ d: Direction) -> CGPoint {
        func axe(_ e: Double, _ demi: Double) -> (Double, Double) {
            let v = 0.5 + 0.5 * tan(max(-1.4, min(1.4, e))) / demi
            let borne = max(-Self.debord, min(1 + Self.debord, v))
            return (max(0, min(1, v)), borne == v ? 0 : e - atan((borne - 0.5) * 2 * demi))
        }
        let (x, dx) = axe(ecartAngle(d.lacet, centre.lacet), demiL)
        let (y, dy) = axe(d.hauteur - centre.hauteur, demiH)
        centre.lacet += dx
        centre.hauteur += dy
        return CGPoint(x: x, y: y)
    }
}

/// Filtre « one euro » : lisse fort quand la main est presque immobile, peu quand elle bouge vite.
struct FiltreEuro {
    var mini = 1.1, reactivite = 9.0
    private var x: Double?, dx = 0.0

    private func alpha(_ f: Double, _ dt: Double) -> Double { let r = 2 * .pi * f * dt; return r / (r + 1) }

    mutating func filtrer(_ v: Double, _ dt: Double) -> Double {
        guard let p = x, dt > 0 else { x = v; return v }
        dx += alpha(1, dt) * ((v - p) / dt - dx)
        let n = p + alpha(mini + reactivite * abs(dx), dt) * (v - p)
        x = n
        return n
    }

    mutating func oublier() { x = nil; dx = 0 }
}

@MainActor final class Pointeur: ObservableObject {
    enum Etape { case hautGauche, basDroite, centre, actif }
    @Published private(set) var etape: Etape = .hautGauche
    @Published var pause = false
    @Published var souci: String?
    let disponible: Bool

    private let capteur = CMMotionManager()
    private var visee = Visee()
    private var fx = FiltreEuro(), fy = FiltreEuro()
    private var direction: Direction?
    private var coin: Direction?
    private var dernier: TimeInterval = 0
    private var fige: CGPoint?, figeJusqua = 0.0
    private var envoye = CGPoint(x: -1, y: -1)
    private weak var liaison: Liaison?
    private let stock = UserDefaults.standard

    init() { disponible = capteur.isDeviceMotionAvailable }

    func demarrer(_ l: Liaison) {
        liaison = l
        if stock.object(forKey: "demiL") != nil {
            visee.demiL = stock.double(forKey: "demiL")
            visee.demiH = stock.double(forKey: "demiH")
            aller(.centre) // la taille de l'écran est connue, il manque seulement où il se trouve
        } else {
            aller(.hautGauche)
        }
        guard disponible else { return }
        capteur.deviceMotionUpdateInterval = 1 / 100
        capteur.startDeviceMotionUpdates(using: .xArbitraryZVertical, to: .main) { [weak self] m, _ in
            guard let m else { return }
            MainActor.assumeIsolated { self?.mesurer(m) }
        }
    }

    func arreter() { capteur.stopDeviceMotionUpdates(); liaison?.cible(nil) }

    private func mesurer(_ m: CMDeviceMotion) {
        // Lignes de la matrice : axes du téléphone vus depuis la pièce. L'axe Y sort par le haut.
        let r = m.attitude.rotationMatrix
        let d = Direction(lacet: atan2(r.m21, r.m22), hauteur: asin(max(-1, min(1, r.m23))))
        let dt = m.timestamp - dernier
        dernier = m.timestamp
        direction = d
        guard etape == .actif, !pause else { return }
        let p = visee.point(d)
        let q = CGPoint(x: fx.filtrer(p.x, dt), y: fy.filtrer(p.y, dt))
        // Pendant un clic, le curseur ne bouge pas tant que la main ne part pas franchement.
        if let f = fige {
            if m.timestamp < figeJusqua && hypot(q.x - f.x, (q.y - f.y) * 0.56) < 0.03 { return }
            fige = nil
        }
        guard abs(q.x - envoye.x) + abs(q.y - envoye.y) > 0.00025 else { return }
        envoye = q
        liaison?.viser(q)
    }

    func clic(_ b: String, _ appui: Bool) {
        if envoye.x >= 0 { fige = envoye }
        figeJusqua = dernier + (appui ? 0.6 : 0.15)
        liaison?.bouton(b, appui)
    }

    func recalibrer() { aller(.hautGauche) }

    func recentrer() {
        guard let direction else { return }
        visee.centre = direction
        fx.oublier(); fy.oublier()
        fige = nil
    }

    func valider() {
        guard let direction else { return }
        souci = nil
        switch etape {
        case .hautGauche: coin = direction; aller(.basDroite)
        case .basDroite:
            guard let coin, visee.calibrer(hautGauche: coin, basDroite: direction) else {
                souci = "Les deux repères semblent au même endroit. Recommence en visant bien chaque rond."
                aller(.hautGauche); return
            }
            stock.set(visee.demiL, forKey: "demiL")
            stock.set(visee.demiH, forKey: "demiH")
            aller(.actif)
        case .centre: recentrer(); aller(.actif)
        case .actif: break
        }
    }

    private func aller(_ e: Etape) {
        etape = e
        fx.oublier(); fy.oublier()
        let b = Visee.bord
        switch e {
        case .hautGauche: liaison?.cible(CGPoint(x: b, y: b))
        case .basDroite: liaison?.cible(CGPoint(x: 1 - b, y: 1 - b))
        case .centre: liaison?.cible(CGPoint(x: 0.5, y: 0.5))
        case .actif: liaison?.cible(nil)
        }
    }
}
