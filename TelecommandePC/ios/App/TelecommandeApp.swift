import SwiftUI
import UIKit

/// Seul l'écran « Ordinateur » tourne en paysage : en mode curseur, on bouge le téléphone dans tous les sens.
final class Delegue: NSObject, UIApplicationDelegate {
    @MainActor static var orientations: UIInterfaceOrientationMask = .portrait {
        didSet {
            for case let s as UIWindowScene in UIApplication.shared.connectedScenes {
                s.keyWindow?.rootViewController?.setNeedsUpdateOfSupportedInterfaceOrientations()
                s.requestGeometryUpdate(.iOS(interfaceOrientations: orientations)) { _ in }
            }
        }
    }
    func application(_ a: UIApplication, supportedInterfaceOrientationsFor w: UIWindow?) -> UIInterfaceOrientationMask { Self.orientations }
}

@main struct TelecommandeApp: App {
    @UIApplicationDelegateAdaptor(Delegue.self) private var delegue
    @StateObject private var liaison = Liaison()
    @Environment(\.scenePhase) private var phase

    var body: some Scene {
        WindowGroup {
            Group {
                if liaison.appairage == nil { AccueilAppairage(recherche: liaison.recherche) } else { Accueil() }
            }
            .environmentObject(liaison)
            .preferredColorScheme(.dark)
            .tint(Couleur.ciel)
            .alert("Télécommande", isPresented: Binding(get: { liaison.message != nil }, set: { if !$0 { liaison.message = nil } })) {
                Button("OK", role: .cancel) {}
            } message: { Text(liaison.message ?? "") }
            .onAppear {
                #if DEBUG
                if let i = CommandLine.arguments.firstIndex(of: "-lien"), CommandLine.arguments.count > i + 1,
                   let a = Appairage(lien: CommandLine.arguments[i + 1]) { liaison.relier(a) }
                #endif
            }
        }
        .onChange(of: phase, initial: true) { _, p in
            if p == .active { liaison.demarrer() } else if p == .background { liaison.arreter() }
        }
    }
}
