import SwiftUI

struct PointeurVue: View {
    @EnvironmentObject private var liaison: Liaison
    @Environment(\.dismiss) private var fermer
    @Environment(\.scenePhase) private var phase
    @StateObject private var pointeur = Pointeur()
    @AppStorage("clavierAuto") private var clavierAuto = true
    @State private var clavier = false
    @State private var gauche = false
    @State private var droit = false

    var body: some View {
        VStack(spacing: 14) {
            HStack {
                Button { fermer() } label: { Image(systemName: "xmark").font(.system(size: 17, weight: .semibold)).frame(width: 46, height: 46).background(Couleur.tuile, in: Circle()) }
                    .accessibilityLabel("Fermer")
                Spacer()
                if pointeur.etape == .actif {
                    Button { pointeur.recalibrer() } label: { Text("Calibrer").font(.subheadline.weight(.medium)).padding(.horizontal, 18).frame(height: 46).background(Couleur.tuile, in: Capsule()) }
                }
            }
            if pointeur.etape == .actif { commandes } else { calibration }
        }
        .padding(.horizontal, 16)
        .padding(.bottom, 8)
        .buttonStyle(Enfonce())
        .background(Couleur.fond.ignoresSafeArea())
        .background(Clavier(ouvert: $clavier, liaison: liaison).frame(width: 1, height: 1))
        .ignoresSafeArea(.keyboard)
        .persistentSystemOverlays(.hidden)
        .onAppear { UIApplication.shared.isIdleTimerDisabled = true; pointeur.demarrer(liaison) }
        .onDisappear { UIApplication.shared.isIdleTimerDisabled = false; pointeur.arreter() }
        .onChange(of: clavier) { _, c in pointeur.pause = c }
        .onChange(of: liaison.saisie) { _, s in if clavierAuto, pointeur.etape == .actif { clavier = s.actif } }
        .onChange(of: liaison.etat) { _, e in if e == .injoignable { fermer() } }
    }

    // MARK: Calibration

    private var calibration: some View {
        VStack(spacing: 22) {
            Spacer()
            ZStack {
                RoundedRectangle(cornerRadius: 12, style: .continuous).fill(Couleur.tuile)
                    .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(Couleur.relief, lineWidth: 5))
                Circle().fill(Couleur.rouge).frame(width: 26, height: 26).overlay(Circle().strokeBorder(.white, lineWidth: 5).padding(5))
                    .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: pointeur.etape == .hautGauche ? .topLeading : pointeur.etape == .basDroite ? .bottomTrailing : .center)
                    .padding(17)
            }
            .aspectRatio(16 / 9, contentMode: .fit)
            .padding(.horizontal, 44)
            .animation(.easeInOut(duration: 0.3), value: pointeur.etape)
            VStack(spacing: 8) {
                Text(pointeur.etape == .hautGauche ? "Vise le rond en haut à gauche" : pointeur.etape == .basDroite ? "Vise le rond en bas à droite" : "Vise le rond au centre")
                    .font(.title2.bold())
                Text(pointeur.disponible ? "Tiens l'iPhone comme une télécommande, le haut vers l'écran, puis touche Valider." : "Les capteurs de mouvement ne sont pas disponibles sur cet appareil.")
                    .font(.subheadline).foregroundStyle(Couleur.doux)
                if let s = pointeur.souci { Text(s).font(.subheadline).foregroundStyle(Couleur.rouge) }
            }
            .multilineTextAlignment(.center)
            .padding(.horizontal, 20)
            Spacer()
            Button { Vibre.action(); pointeur.valider() } label: {
                Text("Valider").font(.title2.bold()).foregroundStyle(.black).frame(maxWidth: .infinity).frame(height: 150)
                    .background(Couleur.texte, in: RoundedRectangle(cornerRadius: 34, style: .continuous))
            }
            if pointeur.etape == .centre {
                Button("Refaire toute la calibration") { pointeur.recalibrer() }.font(.subheadline).foregroundStyle(Couleur.doux).frame(height: 40)
            }
        }
    }

    // MARK: Pointeur

    private var commandes: some View {
        VStack(spacing: 12) {
            Button { Vibre.action(); pointeur.recentrer() } label: {
                Label("Recentrer", systemImage: "scope").font(.headline).frame(maxWidth: .infinity).frame(height: 54)
                    .background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 20, style: .continuous))
            }
            HStack(spacing: 12) {
                VStack(spacing: 12) {
                    pave("Clic", gauche).overlay(ZoneAppui { gauche = $0; if $0 { Vibre.clic() }; pointeur.clic("gauche", $0) })
                        .accessibilityElement().accessibilityLabel("Clic gauche").accessibilityAddTraits(.isButton)
                        .accessibilityAction { liaison.clic() }
                    pave("Clic droit", droit).frame(height: 104).overlay(ZoneAppui { droit = $0; if $0 { Vibre.clic() }; pointeur.clic("droit", $0) })
                        .accessibilityElement().accessibilityLabel("Clic droit").accessibilityAddTraits(.isButton)
                        .accessibilityAction { liaison.clic("droit") }
                }
                BandeDefilement { liaison.molette($0, $1) }.frame(width: 84)
            }
            HStack(spacing: 12) {
                touche("arrow.uturn.backward", "Page précédente") { liaison.touche("navretour") }
                touche("playpause.fill", "Lecture ou pause") { liaison.touche("lecture") }
                touche("keyboard", "Clavier") { clavier = true }
                touche("speaker.minus.fill", "Baisser le son") { liaison.touche("volumemoins") }
                touche("speaker.plus.fill", "Monter le son") { liaison.touche("volumeplus") }
            }
        }
    }

    private func pave(_ t: String, _ tenu: Bool) -> some View {
        RoundedRectangle(cornerRadius: 32, style: .continuous).fill(tenu ? Couleur.ciel : Couleur.tuile)
            .overlay(Text(t).font(.title3.weight(.semibold)).foregroundStyle(tenu ? .black : Couleur.texte))
    }

    private func touche(_ i: String, _ nom: String, _ f: @escaping () -> Void) -> some View {
        Button { Vibre.action(); f() } label: {
            Image(systemName: i).font(.system(size: 18, weight: .semibold)).frame(maxWidth: .infinity).frame(height: 56)
                .background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
        }
        .accessibilityLabel(nom)
    }
}

/// Bande à faire glisser du pouce, avec élan.
struct BandeDefilement: View {
    let envoyer: (Double, Double) -> Void
    @State private var elan = Elan()
    @State private var avant: CGFloat = 0
    @State private var tenue = false

    var body: some View {
        RoundedRectangle(cornerRadius: 32, style: .continuous).fill(Couleur.tuile)
            .overlay {
                VStack {
                    Image(systemName: "chevron.up")
                    Spacer()
                    VStack(spacing: 9) { ForEach(0..<7, id: \.self) { _ in Capsule().frame(width: 30, height: 3) } }.opacity(tenue ? 0.9 : 0.35)
                    Spacer()
                    Image(systemName: "chevron.down")
                }
                .font(.system(size: 18, weight: .bold)).foregroundStyle(tenue ? Couleur.ciel : Couleur.doux).padding(.vertical, 24)
            }
            .contentShape(Rectangle())
            .gesture(DragGesture(minimumDistance: 0)
                .onChanged { g in
                    if !tenue { tenue = true; avant = 0; elan.envoyer = envoyer; elan.arreter() }
                    elan.bouger(0, (g.translation.height - avant) * 1.4)
                    avant = g.translation.height
                }
                .onEnded { g in tenue = false; elan.lancer(0, g.velocity.height * 1.2) })
            .accessibilityElement()
            .accessibilityLabel("Défilement")
            .accessibilityAdjustableAction { envoyer(0, $0 == .increment ? 240 : -240) }
    }
}
