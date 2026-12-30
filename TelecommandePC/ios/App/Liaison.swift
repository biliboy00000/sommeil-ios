import CryptoKit
import Foundation
import Network
import SwiftUI
import UIKit

/// Le PC relié : adresses, clé d'accès et empreinte de son certificat.
struct Appairage: Codable, Equatable {
    var id: String
    var nom: String
    var hotes: [String]
    var port: Int
    var cle: String
    var empreinte: String
    var mac: [String] = []

    init(id: String, nom: String, hotes: [String], port: Int, cle: String, empreinte: String) {
        self.id = id; self.nom = nom; self.hotes = hotes; self.port = port; self.cle = cle; self.empreinte = empreinte
    }

    /// « telecommandepc://relier?h=192.168.1.20&p=8775&k=…&e=…&id=…&nom=… »
    init?(lien: String) {
        guard let c = URLComponents(string: lien), c.scheme == "telecommandepc" else { return nil }
        func v(_ n: String) -> String? {
            let s = c.queryItems?.first { $0.name == n }?.value?.replacingOccurrences(of: "+", with: " ")
            return (s ?? "").isEmpty ? nil : s
        }
        guard let cle = v("k"), let e = v("e"), let id = v("id") else { return nil }
        self.init(id: id, nom: v("nom") ?? "PC", hotes: (v("h") ?? "").split(separator: ",").map(String.init),
                  port: Int(v("p") ?? "") ?? 8775, cle: cle, empreinte: e)
    }
}

struct Bouton: Codable, Identifiable, Equatable {
    struct Action: Codable, Equatable { var type: String }
    var id: String
    var nom: String
    var icone: String
    var fond: String
    var action: Action
}

struct EcranPC: Codable, Identifiable, Equatable {
    var id: String
    var nom: String
    var l: Int
    var h: Int
    var principal: Bool
}

struct FenetrePC: Codable, Identifiable, Equatable {
    var id: UInt64
    var titre: String
    var app: String
    var garder: Bool
}

struct BilanCinema: Equatable {
    var fermees: Int
    var restantes: [FenetrePC]
    var nuit: String
}

struct Saisie: Equatable {
    var actif: Bool
    var zone: CGRect
    var numero: Int
}

func base64url(_ d: Data) -> String {
    d.base64EncodedString().replacingOccurrences(of: "+", with: "-").replacingOccurrences(of: "/", with: "_")
        .replacingOccurrences(of: "=", with: "")
}

/// N'accepte que le certificat dont l'empreinte est connue. Sans empreinte (liaison par code), retient celle du PC.
final class Verificateur: NSObject, URLSessionDelegate {
    let attendue: String?
    private(set) var vue: String?
    init(_ e: String?) { attendue = e }

    func urlSession(_ session: URLSession, didReceive defi: URLAuthenticationChallenge,
                    completionHandler: @escaping (URLSession.AuthChallengeDisposition, URLCredential?) -> Void) {
        guard defi.protectionSpace.authenticationMethod == NSURLAuthenticationMethodServerTrust,
              let t = defi.protectionSpace.serverTrust,
              let c = (SecTrustCopyCertificateChain(t) as? [SecCertificate])?.first else {
            completionHandler(.cancelAuthenticationChallenge, nil); return
        }
        let e = base64url(Data(SHA256.hash(data: SecCertificateCopyData(c) as Data)))
        if let attendue, attendue != e { completionHandler(.cancelAuthenticationChallenge, nil); return }
        vue = e
        completionHandler(.useCredential, URLCredential(trust: t))
    }
}

/// Recherche des PC sur le Wi-Fi (Bonjour).
@MainActor final class Recherche: ObservableObject {
    struct PC: Identifiable, Equatable { let id: String; let nom: String; let endpoint: NWEndpoint }
    @Published private(set) var pcs: [PC] = []
    private var nav: NWBrowser?

    func demarrer() {
        guard nav == nil else { return }
        let n = NWBrowser(for: .bonjourWithTXTRecord(type: "_telecopc._tcp", domain: nil), using: .tcp)
        n.browseResultsChangedHandler = { [weak self] r, _ in
            let l = r.compactMap { x -> PC? in
                guard case .bonjour(let t) = x.metadata, let id = t["id"] else { return nil }
                return PC(id: id, nom: t["nom"] ?? "PC", endpoint: x.endpoint)
            }
            Task { @MainActor in self?.pcs = l }
        }
        n.start(queue: .main)
        nav = n
    }

    func arreter() { nav?.cancel(); nav = nil; pcs = [] }

    /// Adresse et port réels d'un PC trouvé.
    static func adresse(_ e: NWEndpoint) async -> (String, Int)? {
        let p = NWParameters.tcp
        (p.defaultProtocolStack.internetProtocol as? NWProtocolIP.Options)?.version = .v4
        let c = NWConnection(to: e, using: p)
        return await withCheckedContinuation { suite in
            nonisolated(unsafe) var fini = false // tout se passe sur la file principale
            @Sendable func rendre(_ v: (String, Int)?) {
                guard !fini else { return }
                fini = true
                c.cancel()
                suite.resume(returning: v)
            }
            c.stateUpdateHandler = { etat in
                switch etat {
                case .ready:
                    if case .hostPort(let h, let port)? = c.currentPath?.remoteEndpoint {
                        let s = "\(h)".split(separator: "%").first.map(String.init) ?? "\(h)"
                        rendre((s, Int(port.rawValue)))
                    } else { rendre(nil) }
                case .failed, .cancelled: rendre(nil)
                default: break
                }
            }
            c.start(queue: .main)
            DispatchQueue.main.asyncAfter(deadline: .now() + 4) { rendre(nil) }
        }
    }
}

/// La liaison avec le PC et tout ce qu'il nous apprend.
@MainActor final class Liaison: ObservableObject {
    enum Etat { case arretee, recherche, connectee, injoignable }

    @Published var appairage: Appairage? { didSet { enregistrer() } }
    @Published private(set) var etat: Etat = .arretee
    @Published private(set) var boutons: [Bouton] = []
    @Published private(set) var ecrans: [EcranPC] = []
    @Published private(set) var ecran = ""
    @Published private(set) var verrouille = false
    @Published private(set) var icones: [String: UIImage] = [:]
    @Published private(set) var fenetres: [FenetrePC]?
    @Published var bilan: BilanCinema?
    @Published private(set) var saisie = Saisie(actif: false, zone: .zero, numero: 0)
    @Published private(set) var arret: (action: String, fin: Date)?
    @Published var message: String?
    @Published private(set) var annonce: String?

    let recherche = Recherche()
    private var ws: URLSessionWebSocketTask?
    private var boucle: Task<Void, Never>?
    private var hote = ""
    private var demandees: Set<String> = []
    private let stock = UserDefaults.standard

    var choisi: EcranPC? { ecrans.first { $0.id == ecran } ?? ecrans.first }

    init() {
        if let d = stock.data(forKey: "appairage") { appairage = try? JSONDecoder().decode(Appairage.self, from: d) }
        if let d = stock.data(forKey: "boutons"), let b = try? JSONDecoder().decode([Bouton].self, from: d) { appliquer(b) }
    }

    private func enregistrer() {
        stock.set(appairage.flatMap { try? JSONEncoder().encode($0) }, forKey: "appairage")
    }

    // MARK: Connexion

    static func session(_ e: String?) -> (URLSession, Verificateur) {
        let v = Verificateur(e), c = URLSessionConfiguration.ephemeral
        c.timeoutIntervalForRequest = 60 * 60 * 24
        c.waitsForConnectivity = false
        return (URLSession(configuration: c, delegate: v, delegateQueue: nil), v)
    }

    func demande(_ chemin: String) -> URLRequest? {
        guard let a = appairage, !hote.isEmpty, let u = URL(string: "wss://\(hote):\(a.port)\(chemin)") else { return nil }
        var r = URLRequest(url: u)
        r.setValue("Bearer \(a.cle)", forHTTPHeaderField: "Authorization")
        return r
    }

    func demarrer() {
        guard appairage != nil, boucle == nil else { return }
        etat = .recherche
        recherche.demarrer()
        boucle = Task { [weak self] in
            var essais = 0
            while !Task.isCancelled {
                guard let self, let a = self.appairage else { return }
                let reussi = await self.tenter(a)
                if Task.isCancelled { return }
                essais = reussi ? 0 : essais + 1
                self.etat = essais >= 2 ? .injoignable : .recherche
                self.recherche.demarrer()
                try? await Task.sleep(for: .seconds(reussi ? 0.4 : min(4, Double(essais))))
            }
        }
    }

    func arreter() {
        boucle?.cancel(); boucle = nil
        ws?.cancel(with: .goingAway, reason: nil); ws = nil
        recherche.arreter()
        etat = .arretee
    }

    func reessayer() { arreter(); demarrer() }

    func oublier() {
        arreter()
        appairage = nil
        appliquer([])
        stock.removeObject(forKey: "boutons")
    }

    func relier(_ a: Appairage) { arreter(); appairage = a; demarrer() }

    /// Essaie chaque adresse connue. Rend vrai si la liaison a été établie (même perdue ensuite).
    private func tenter(_ a: Appairage) async -> Bool {
        var liste = a.hotes
        if let pc = recherche.pcs.first(where: { $0.id == a.id }), let (h, _) = await Recherche.adresse(pc.endpoint) {
            liste.removeAll { $0 == h }
            liste.insert(h, at: 0)
        }
        for h in liste where !Task.isCancelled {
            hote = h
            guard let r = demande("/ws") else { continue }
            let (s, _) = Self.session(a.empreinte)
            defer { s.finishTasksAndInvalidate() }
            let t = s.webSocketTask(with: r)
            t.maximumMessageSize = 8 << 20
            t.resume()
            let garde = Task { try? await Task.sleep(for: .seconds(3)); if !Task.isCancelled { t.cancel() } }
            guard let premier = try? await t.receive() else { garde.cancel(); continue }
            garde.cancel()
            if Task.isCancelled { t.cancel(); return false }
            ws = t
            traiter(premier)
            etat = .connectee
            recherche.arreter()
            if a.hotes.first != h, var n = appairage {
                n.hotes.removeAll { $0 == h }
                n.hotes.insert(h, at: 0)
                appairage = n
            }
            while let m = try? await t.receive() { traiter(m) }
            if ws === t { ws = nil }
            return true
        }
        return false
    }

    private func traiter(_ m: URLSessionWebSocketTask.Message) {
        guard case .string(let s) = m, let d = s.data(using: .utf8),
              let j = try? JSONSerialization.jsonObject(with: d) as? [String: Any], let t = j["t"] as? String else { return }
        func lire<T: Decodable>(_ v: Any?) -> T? {
            guard let v, JSONSerialization.isValidJSONObject(v), let d = try? JSONSerialization.data(withJSONObject: v) else { return nil }
            return try? JSONDecoder().decode(T.self, from: d)
        }
        switch t {
        case "infos":
            if let b: [Bouton] = lire(j["boutons"]) {
                appliquer(b)
                stock.set(try? JSONEncoder().encode(b), forKey: "boutons")
            }
            ecrans = lire(j["ecrans"]) ?? []
            ecran = j["ecran"] as? String ?? ""
            verrouille = j["verrouille"] as? Bool ?? false
            if var a = appairage {
                a.nom = j["nom"] as? String ?? a.nom
                if let mac = j["mac"] as? [String], !mac.isEmpty { a.mac = mac }
                if a != appairage { appairage = a }
            }
        case "icone":
            if let id = j["id"] as? String, let p = j["png"] as? String, let d = Data(base64Encoded: p), let i = UIImage(data: d) {
                icones[id] = i
                try? d.write(to: Self.fichierIcone(id))
            }
        case "fenetres": fenetres = lire(j["liste"]) ?? []
        case "cinema":
            bilan = BilanCinema(fermees: j["fermees"] as? Int ?? 0, restantes: lire(j["restantes"]) ?? [], nuit: j["nuit"] as? String ?? "")
        case "saisie":
            func n(_ k: String) -> Double { (j[k] as? NSNumber)?.doubleValue ?? 0 }
            saisie = Saisie(actif: j["actif"] as? Bool ?? false, zone: CGRect(x: n("x"), y: n("y"), width: n("l"), height: n("h")),
                            numero: saisie.numero + 1)
        case "arret":
            let a = j["a"] as? String ?? ""
            arret = a.isEmpty ? nil : (a, Date().addingTimeInterval((j["s"] as? NSNumber)?.doubleValue ?? 0))
        case "fait":
            let a = j["texte"] as? String
            annonce = a
            Vibre.succes()
            DispatchQueue.main.asyncAfter(deadline: .now() + 2.2) { [weak self] in if self?.annonce == a { self?.annonce = nil } }
        case "erreur": message = j["message"] as? String
        default: break
        }
    }

    // MARK: Icônes

    private static func fichierIcone(_ id: String) -> URL {
        URL.cachesDirectory.appending(path: "icone-\(id.filter { $0.isLetter || $0.isNumber || $0 == "-" }).png")
    }

    private func appliquer(_ b: [Bouton]) {
        boutons = b
        for x in b where icones[x.icone] == nil {
            if let i = UIImage(contentsOfFile: Self.fichierIcone(x.icone).path) { icones[x.icone] = i }
            else if ws != nil || etat == .recherche, demandees.insert(x.icone).inserted {
                // la liaison vient de s'ouvrir : laisse finir la réception en cours
                DispatchQueue.main.async { self.envoyer(["t": "icone", "id": x.icone]); self.demandees.remove(x.icone) }
            }
        }
    }

    // MARK: Commandes

    func envoyer(_ m: [String: Any]) {
        guard let ws, let d = try? JSONSerialization.data(withJSONObject: m), let s = String(data: d, encoding: .utf8) else { return }
        ws.send(.string(s)) { _ in }
    }

    func touche(_ k: String..., fois: Int = 1) { envoyer(["t": "touche", "k": k, "n": fois]) }
    func touches(_ k: [String]) { envoyer(["t": "touche", "k": k, "n": 1]) }
    func texte(_ s: String) { envoyer(["t": "texte", "texte": s]) }
    func bouton(_ b: String, _ appui: Bool, a p: CGPoint? = nil) { envoyer(avec(p, ["t": "bouton", "b": b, "appui": appui])) }
    func clic(_ b: String = "gauche", a p: CGPoint? = nil) { envoyer(avec(p, ["t": "clic", "b": b, "n": 1])) }
    func viser(_ p: CGPoint) { envoyer(avec(p, ["t": "viser"])) }
    func molette(_ dx: Double, _ dy: Double, a p: CGPoint? = nil) { envoyer(avec(p, ["t": "molette", "dx": dx, "dy": dy])) }
    func alimentation(_ a: String) { envoyer(["t": "alimentation", "a": a]) }
    func cible(_ p: CGPoint?) { envoyer(avec(p, ["t": "cible"])) }
    func preparerCinema() { fenetres = nil; bilan = nil; envoyer(["t": "cinema_preparer"]) }

    func garder(_ app: String, _ oui: Bool) {
        envoyer(["t": "garder", "app": app, "garder": oui])
        fenetres = fenetres?.map { var f = $0; if f.app == app { f.garder = oui }; return f }
    }

    private func avec(_ p: CGPoint?, _ m: [String: Any]) -> [String: Any] {
        guard let p else { return m }
        var m = m
        m["x"] = Double(p.x); m["y"] = Double(p.y)
        return m
    }

    /// Paquet « Wake-on-LAN ». Marche surtout avec un PC en Ethernet dont le BIOS l'autorise.
    func reveiller() {
        guard let a = appairage else { return }
        for mac in a.mac {
            let o = mac.split(separator: ":").compactMap { UInt8($0, radix: 16) }
            guard o.count == 6 else { continue }
            let paquet = Data(repeating: 0xFF, count: 6) + Data((0..<16).flatMap { _ in o })
            for h in a.hotes {
                let diffusion = h.split(separator: ".").dropLast().joined(separator: ".") + ".255"
                for cible in [h, diffusion] {
                    let c = NWConnection(host: NWEndpoint.Host(cible), port: 9, using: .udp)
                    c.start(queue: .main)
                    c.send(content: paquet, completion: .contentProcessed { _ in c.cancel() })
                    DispatchQueue.main.asyncAfter(deadline: .now() + 3) { c.cancel() }
                }
            }
        }
        reessayer()
    }

    // MARK: Liaison par code

    func relier(pc: Recherche.PC, code: String) async throws {
        struct Reponse: Decodable { let cle: String; let id: String; let nom: String }
        struct Souci: LocalizedError { let errorDescription: String? }
        guard let (h, port) = await Recherche.adresse(pc.endpoint), let u = URL(string: "https://\(h):\(port)/appairer") else {
            throw Souci(errorDescription: "Ce PC ne répond pas. Vérifie que Windows autorise la télécommande sur le réseau.")
        }
        let (s, v) = Self.session(nil)
        defer { s.finishTasksAndInvalidate() }
        var r = URLRequest(url: u, timeoutInterval: 8)
        r.httpMethod = "POST"
        r.httpBody = try JSONEncoder().encode(["code": code])
        let (d, rep) = try await s.data(for: r)
        guard (rep as? HTTPURLResponse)?.statusCode == 200, let e = v.vue else {
            throw Souci(errorDescription: "Ce code n'est pas le bon. Il change après cinq erreurs : regarde celui affiché sur le PC.")
        }
        let x = try JSONDecoder().decode(Reponse.self, from: d)
        relier(Appairage(id: x.id, nom: x.nom, hotes: [h], port: port, cle: x.cle, empreinte: e))
    }
}
