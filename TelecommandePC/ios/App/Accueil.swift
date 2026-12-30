import SwiftUI

struct Accueil: View {
    enum Page: String, Identifiable { case alimentation, cinema, reglages; var id: String { rawValue } }
    enum Plein: String, Identifiable { case pointeur, ordinateur; var id: String { rawValue } }

    @EnvironmentObject private var liaison: Liaison
    @State private var page: Page?
    @State private var plein: Plein?

    private var enLigne: Bool { liaison.etat == .connectee }

    var body: some View {
        GeometryReader { g in
            let petit = g.size.height < 700
            VStack(spacing: petit ? 10 : 18) {
                entete
                if let a = liaison.arret { BandeauArret(action: a.action, fin: a.fin) }
                if liaison.etat == .injoignable { horsLigne }
                ScrollView {
                    LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 13), count: 4), spacing: petit ? 10 : 16) {
                        ForEach(liaison.boutons) { b in
                            Button { appuyer(b) } label: { Tuile(bouton: b, image: liaison.icones[b.icone]) }.buttonStyle(Enfonce())
                        }
                    }
                    .padding(.vertical, 4)
                }
                .scrollBounceBehavior(.basedOnSize)
                .scrollIndicators(.hidden)
                .opacity(enLigne ? 1 : 0.45)
                Commandes(hauteur: petit ? 164 : 196).opacity(enLigne ? 1 : 0.45).disabled(!enLigne)
            }
            .padding(.horizontal, 20)
            .padding(.bottom, petit ? 8 : 4)
        }
        .background(Couleur.fond.ignoresSafeArea())
        .foregroundStyle(Couleur.texte)
        .overlay(alignment: .top) {
            if let a = liaison.annonce {
                Label(a, systemImage: "checkmark.circle.fill").font(.subheadline.weight(.semibold)).foregroundStyle(.black)
                    .padding(.horizontal, 18).frame(height: 46).background(Couleur.ciel, in: Capsule()).padding(.top, 2)
                    .transition(.move(edge: .top).combined(with: .opacity))
            }
        }
        .animation(.snappy, value: liaison.annonce)
        .onAppear { Vibre.preparer() }
        .sheet(item: $page) { p in
            Group {
                switch p {
                case .alimentation: FeuilleAlimentation()
                case .cinema: FeuilleCinema()
                case .reglages: Reglages()
                }
            }
            .presentationBackground(Couleur.fond)
            .foregroundStyle(Couleur.texte)
        }
        .fullScreenCover(item: $plein) { p in
            Group {
                switch p {
                case .pointeur: PointeurVue()
                case .ordinateur: OrdinateurVue()
                }
            }
            .foregroundStyle(Couleur.texte)
        }
        #if DEBUG
        .task {
            // Captures d'écran automatiques : -page cinema, -page pointeur…
            guard let i = CommandLine.arguments.firstIndex(of: "-page"), CommandLine.arguments.count > i + 1 else { return }
            try? await Task.sleep(for: .seconds(3))
            page = Page(rawValue: CommandLine.arguments[i + 1])
            plein = Plein(rawValue: CommandLine.arguments[i + 1])
        }
        #endif
    }

    private var entete: some View {
        HStack(spacing: 9) {
            Circle().fill(enLigne ? Color.green : liaison.etat == .injoignable ? Couleur.rouge : .orange).frame(width: 9, height: 9)
            Text(liaison.appairage?.nom ?? "PC").font(.headline).lineLimit(1)
            if !enLigne { Text(liaison.etat == .injoignable ? "hors ligne" : "connexion…").font(.subheadline).foregroundStyle(Couleur.doux) }
            Spacer()
            Button { page = .reglages } label: {
                Image(systemName: "gearshape.fill").font(.system(size: 18)).foregroundStyle(Couleur.doux).frame(width: 44, height: 44)
            }
            .accessibilityLabel("Réglages")
        }
        .padding(.top, 4)
    }

    private var horsLigne: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Le PC ne répond pas. Il est peut-être éteint, en veille ou sur un autre Wi-Fi.").font(.subheadline)
            HStack {
                Button("Réessayer") { Vibre.action(); liaison.reessayer() }.buttonStyle(.borderedProminent).foregroundStyle(.black)
                Button("Réveiller le PC") { Vibre.action(); liaison.reveiller() }.buttonStyle(.bordered)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(16)
        .background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 20, style: .continuous))
    }

    private func appuyer(_ b: Bouton) {
        Vibre.action()
        guard enLigne else { liaison.reessayer(); return }
        switch b.action.type {
        case "alimentation": page = .alimentation
        case "cinema": page = .cinema
        case "pointeur": plein = .pointeur
        case "ordinateur": plein = .ordinateur
        default: liaison.envoyer(["t": "appuyer", "id": b.id])
        }
    }
}

struct Tuile: View {
    let bouton: Bouton
    let image: UIImage?

    var body: some View {
        VStack(spacing: 6) {
            RoundedRectangle(cornerRadius: 21, style: .continuous)
                .fill(Color(hexa: bouton.fond))
                .overlay {
                    if let image { Image(uiImage: image).resizable().interpolation(.high).scaledToFill() }
                    else { Text(bouton.nom.prefix(1)).font(.title.bold()) }
                }
                .clipShape(RoundedRectangle(cornerRadius: 21, style: .continuous))
                .overlay(RoundedRectangle(cornerRadius: 21, style: .continuous).strokeBorder(.white.opacity(0.09)))
                .aspectRatio(1, contentMode: .fit)
            Text(bouton.nom).font(.caption).lineLimit(1).minimumScaleFactor(0.75)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(bouton.nom)
        .accessibilityAddTraits(.isButton)
    }
}

/// La moitié basse, sous le pouce : volume, flèches, retour et lecture.
struct Commandes: View {
    @EnvironmentObject private var liaison: Liaison
    let hauteur: CGFloat

    var body: some View {
        VStack(spacing: 14) {
            HStack(spacing: 16) {
                colonne {
                    Repetee(nom: "Monter le son") { liaison.touche("volumeplus") } contenu: { case_("plus", $0) }
                    Button { Vibre.action(); liaison.touche("muet") } label: { case_("speaker.slash.fill", false) }.accessibilityLabel("Couper le son")
                    Repetee(nom: "Baisser le son") { liaison.touche("volumemoins") } contenu: { case_("minus", $0) }
                }
                Fleches().frame(width: hauteur, height: hauteur)
                colonne {
                    Button { Vibre.action(); liaison.touche("navretour") } label: { case_("arrow.uturn.backward", false) }.accessibilityLabel("Page précédente")
                    Button { Vibre.action(); liaison.touche("echap") } label: { Text("Échap").font(.footnote.weight(.semibold)).frame(maxWidth: .infinity, maxHeight: .infinity) }
                    Button { Vibre.action(); liaison.touche("f") } label: { case_("arrow.up.left.and.arrow.down.right", false) }.accessibilityLabel("Vidéo en plein écran")
                }
            }
            .frame(height: hauteur)
            HStack(spacing: 10) {
                lecture("backward.end.fill", "Précédent", "precedent")
                lecture("playpause.fill", "Lecture ou pause", "lecture").frame(maxWidth: .infinity)
                lecture("forward.end.fill", "Suivant", "suivant")
            }
            .frame(height: 54)
        }
        .buttonStyle(Enfonce())
    }

    private func colonne<C: View>(@ViewBuilder _ c: () -> C) -> some View {
        VStack(spacing: 0, content: c).frame(maxWidth: .infinity).background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 26, style: .continuous))
    }

    private func case_(_ i: String, _ tenue: Bool) -> some View {
        Image(systemName: i).font(.system(size: 19, weight: .semibold)).frame(maxWidth: .infinity, maxHeight: .infinity)
            .foregroundStyle(tenue ? Couleur.ciel : Couleur.texte)
    }

    private func lecture(_ i: String, _ nom: String, _ k: String) -> some View {
        Button { Vibre.action(); liaison.touche(k) } label: {
            Image(systemName: i).font(.system(size: 20, weight: .semibold)).frame(maxWidth: .infinity, maxHeight: .infinity)
                .background(Couleur.tuile, in: Capsule())
        }
        .accessibilityLabel(nom)
    }
}

struct Fleches: View {
    @EnvironmentObject private var liaison: Liaison

    var body: some View {
        GeometryReader { g in
            let t = g.size.width
            ZStack {
                Circle().fill(Couleur.tuile)
                fleche("chevron.up", "Haut", "haut", 0, -t * 0.345, t)
                fleche("chevron.down", "Bas", "bas", 0, t * 0.345, t)
                fleche("chevron.left", "Gauche", "gauche", -t * 0.345, 0, t)
                fleche("chevron.right", "Droite", "droite", t * 0.345, 0, t)
                Button { Vibre.action(); liaison.touche("entree") } label: {
                    Text("OK").font(.system(size: 18, weight: .bold)).frame(width: t * 0.38, height: t * 0.38).background(Couleur.relief, in: Circle())
                }
                .buttonStyle(Enfonce())
            }
            .frame(width: t, height: t)
        }
    }

    private func fleche(_ i: String, _ nom: String, _ k: String, _ x: CGFloat, _ y: CGFloat, _ t: CGFloat) -> some View {
        Repetee(nom: nom) { liaison.touche(k) } contenu: { tenue in
            Image(systemName: i).font(.system(size: 21, weight: .bold)).foregroundStyle(tenue ? Couleur.ciel : Couleur.texte)
                .frame(width: x == 0 ? t * 0.42 : t * 0.3, height: x == 0 ? t * 0.3 : t * 0.42)
                .contentShape(Rectangle())
        }
        .offset(x: x, y: y)
    }
}

struct BandeauArret: View {
    @EnvironmentObject private var liaison: Liaison
    let action: String
    let fin: Date

    var body: some View {
        HStack {
            TimelineView(.periodic(from: .now, by: 0.5)) { t in
                let s = max(0, Int(fin.timeIntervalSince(t.date).rounded(.up)))
                Text(s > 0 ? "\(action == "eteindre" ? "Extinction" : "Redémarrage") dans \(s) s" : "\(action == "eteindre" ? "Extinction" : "Redémarrage") en cours")
                    .font(.headline).monospacedDigit()
            }
            Spacer()
            Button("Annuler") { Vibre.action(); liaison.alimentation("annuler") }.buttonStyle(.borderedProminent).tint(Couleur.texte).foregroundStyle(.black)
        }
        .padding(14)
        .background(Couleur.rouge.opacity(0.28), in: RoundedRectangle(cornerRadius: 20, style: .continuous))
    }
}

// MARK: - Menu du premier bouton

struct FeuilleAlimentation: View {
    @EnvironmentObject private var liaison: Liaison
    @Environment(\.dismiss) private var fermer

    var body: some View {
        VStack(spacing: 12) {
            grand("Éteindre", "power", Couleur.rouge, "eteindre")
            grand("Mettre en veille", "moon.fill", Couleur.ciel, "veille")
            grand("Redémarrer", "arrow.clockwise", .orange, "redemarrer")
            HStack(spacing: 12) {
                petit("Verrouiller", "lock.fill", "verrouiller")
                petit("Écran noir", "display", "ecran")
            }
            Text("Éteindre et redémarrer attendent 10 secondes, le temps d'annuler.").font(.footnote).foregroundStyle(Couleur.doux)
        }
        .padding(20)
        .padding(.top, 14)
        .buttonStyle(Enfonce())
        .presentationDetents([.height(388)])
        .presentationDragIndicator(.visible)
    }

    private func faire(_ a: String) { Vibre.action(); liaison.alimentation(a); fermer() }

    private func grand(_ t: String, _ i: String, _ c: Color, _ a: String) -> some View {
        Button { faire(a) } label: {
            HStack(spacing: 16) {
                Image(systemName: i).font(.system(size: 21, weight: .semibold)).foregroundStyle(c).frame(width: 30)
                Text(t).font(.title3.weight(.semibold))
                Spacer()
            }
            .padding(.horizontal, 20).frame(height: 66)
            .background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 20, style: .continuous))
        }
    }

    private func petit(_ t: String, _ i: String, _ a: String) -> some View {
        Button { faire(a) } label: {
            Label(t, systemImage: i).font(.subheadline.weight(.medium)).frame(maxWidth: .infinity).frame(height: 50)
                .background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
        }
    }
}

// MARK: - Mode cinéma

struct FeuilleCinema: View {
    @EnvironmentObject private var liaison: Liaison
    @Environment(\.dismiss) private var fermer
    @AppStorage("cinemaDirect") private var direct = false
    @State private var enCours = false

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text(titre).font(.title2.bold()).padding(.top, 26)
            if let b = liaison.bilan { bilan(b) } else { preparation }
        }
        .padding(.horizontal, 20)
        .padding(.bottom, 12)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
        .onAppear { if direct { lancer() } else { liaison.preparerCinema() } }
        .onDisappear { liaison.bilan = nil }
        .onChange(of: liaison.bilan) { _, b in
            guard let b else { return }
            enCours = false
            if b.restantes.isEmpty { Vibre.succes() }
        }
    }

    private var titre: String {
        guard let b = liaison.bilan else { return "Mode cinéma" }
        return b.restantes.isEmpty ? "Bon film !" : b.restantes.count == 1 ? "Une app attend ta réponse" : "\(b.restantes.count) apps attendent ta réponse"
    }

    private func lancer() { liaison.bilan = nil; enCours = true; liaison.envoyer(["t": "cinema"]) }

    @ViewBuilder private var preparation: some View {
        if let f = liaison.fenetres, !direct {
            let n = f.filter { !$0.garder }.count
            Text(f.isEmpty ? "Aucune app n'est ouverte. L'éclairage nocturne sera coupé s'il est allumé."
                 : "Ces apps vont se fermer et l'éclairage nocturne sera coupé. Décoche celles à laisser ouvertes, le choix est retenu.")
                .font(.subheadline).foregroundStyle(Couleur.doux)
            ScrollView {
                VStack(spacing: 8) {
                    ForEach(f) { x in
                        Button { Vibre.action(); liaison.garder(x.app, !x.garder) } label: {
                            HStack(spacing: 13) {
                                Image(systemName: x.garder ? "circle" : "checkmark.circle.fill").font(.title3).foregroundStyle(x.garder ? Couleur.doux : Couleur.rouge)
                                VStack(alignment: .leading, spacing: 1) {
                                    Text(x.titre).lineLimit(1)
                                    Text(x.garder ? "Reste ouverte" : x.app.replacingOccurrences(of: ".exe", with: "")).font(.caption).foregroundStyle(Couleur.doux)
                                }
                                Spacer(minLength: 0)
                            }
                            .padding(.horizontal, 14).frame(minHeight: 54)
                            .background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 16, style: .continuous))
                        }
                        .buttonStyle(Enfonce())
                    }
                }
            }
            principal(enCours ? "Fermeture…" : n == 0 ? "Lancer le mode cinéma" : n == 1 ? "Fermer 1 app" : "Fermer \(n) apps") { Vibre.action(); lancer() }.disabled(enCours)
        } else {
            ProgressView(direct ? "Fermeture des apps…" : "Lecture des apps ouvertes…").frame(maxWidth: .infinity, minHeight: 160)
        }
    }

    @ViewBuilder private func bilan(_ b: BilanCinema) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Label(b.fermees == 0 ? "Aucune app fermée" : b.fermees == 1 ? "1 app fermée" : "\(b.fermees) apps fermées", systemImage: "checkmark")
            if b.nuit == "coupe" { Label("Éclairage nocturne coupé", systemImage: "checkmark") }
            if b.nuit == "deja" { Label("L'éclairage nocturne était déjà éteint", systemImage: "checkmark") }
            if b.nuit == "erreur" { Label("L'éclairage nocturne n'a pas pu être coupé", systemImage: "exclamationmark.triangle") }
        }
        .foregroundStyle(Couleur.doux)
        if !b.restantes.isEmpty {
            Text("Elles demandent sûrement s'il faut enregistrer. Forcer la fermeture perd ce qui n'est pas enregistré.").font(.subheadline)
            ScrollView {
                VStack(alignment: .leading, spacing: 8) {
                    ForEach(b.restantes) { x in
                        Text(x.titre).lineLimit(1).frame(maxWidth: .infinity, minHeight: 46, alignment: .leading).padding(.horizontal, 14)
                            .background(Couleur.tuile, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                    }
                }
            }
            Button("Forcer la fermeture", role: .destructive) {
                Vibre.action()
                liaison.envoyer(["t": "cinema_forcer", "ids": b.restantes.map { NSNumber(value: $0.id) }])
            }
            .frame(maxWidth: .infinity, minHeight: 44)
        } else { Spacer() }
        principal("Terminé") { fermer() }
    }

    private func principal(_ t: String, _ f: @escaping () -> Void) -> some View {
        Button(action: f) {
            Text(t).font(.headline).foregroundStyle(.black).frame(maxWidth: .infinity).frame(height: 54)
                .background(Couleur.texte, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
        }
        .buttonStyle(Enfonce())
    }
}

// MARK: - Réglages

struct Reglages: View {
    @EnvironmentObject private var liaison: Liaison
    @Environment(\.dismiss) private var fermer
    @AppStorage("cinemaDirect") private var direct = false
    @AppStorage("vitesse") private var vitesse = 1.4
    @AppStorage("clavierAuto") private var clavierAuto = true
    @AppStorage("vibration") private var vibration = 2
    @State private var confirmer = false

    var body: some View {
        NavigationStack {
            Form {
                Section("Vibration des boutons") {
                    Picker("Vibration", selection: $vibration) {
                        Text("Aucune").tag(0); Text("Légère").tag(1); Text("Normale").tag(2); Text("Forte").tag(3)
                    }
                    .pickerStyle(.segmented)
                    .onChange(of: vibration) { _, _ in Vibre.touche() }
                }
                if liaison.ecrans.count > 1 {
                    Section("Écran piloté") {
                        Picker("Écran", selection: Binding(get: { liaison.ecran }, set: { liaison.envoyer(["t": "choisir_ecran", "id": $0]) })) {
                            ForEach(liaison.ecrans) { Text(verbatim: "\($0.nom)  \($0.l) × \($0.h)").tag($0.id) }
                        }
                        .pickerStyle(.inline).labelsHidden()
                    }
                }
                Section {
                    Toggle("Ouvrir le clavier tout seul", isOn: $clavierAuto)
                    VStack(alignment: .leading) {
                        Text("Vitesse du pavé tactile")
                        Slider(value: $vitesse, in: 0.6...3) { Text("Vitesse") } minimumValueLabel: { Image(systemName: "tortoise") } maximumValueLabel: { Image(systemName: "hare") }
                    }
                } footer: { Text("Le clavier s'ouvre quand tu cliques dans un champ de texte du PC.") }
                Section {
                    Toggle("Lancer le mode cinéma sans demander", isOn: $direct)
                } footer: { Text("Les apps se ferment dès l'appui, sans montrer la liste.") }
                Section {
                    LabeledContent("PC", value: liaison.appairage?.nom ?? "")
                    LabeledContent("Adresse", value: liaison.appairage?.hotes.first ?? "")
                    Button("Oublier ce PC", role: .destructive) { confirmer = true }
                } footer: { Text("Les boutons se modifient sur le PC : icône Télécommande près de l'horloge.") }
            }
            .scrollContentBackground(.hidden)
            .navigationTitle("Réglages")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { Button("OK") { fermer() } }
            .confirmationDialog("Oublier ce PC ?", isPresented: $confirmer, titleVisibility: .visible) {
                Button("Oublier", role: .destructive) { fermer(); liaison.oublier() }
            } message: { Text("Il faudra rescanner le QR code pour le retrouver.") }
        }
    }
}
