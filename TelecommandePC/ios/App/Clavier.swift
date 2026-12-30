import SwiftUI
import UIKit

/// Le clavier de l'iPhone relié au PC : chaque lettre part tout de suite. Une rangée ajoute les touches
/// qui manquent (Échap, Ctrl, flèches…).
struct Clavier: UIViewRepresentable {
    @Binding var ouvert: Bool
    let liaison: Liaison

    func makeUIView(context: Context) -> ChampClavier {
        let v = ChampClavier()
        v.liaison = liaison
        return v
    }

    func updateUIView(_ v: ChampClavier, context: Context) {
        v.ferme = { if ouvert { ouvert = false } }
        let voulu = ouvert
        guard voulu != v.isFirstResponder else { return }
        DispatchQueue.main.async { _ = voulu ? v.becomeFirstResponder() : v.resignFirstResponder() }
    }
}

final class ChampClavier: UIView, UIKeyInput {
    weak var liaison: Liaison?
    var ferme: () -> Void = {}
    private var modifs: [String] = [] { didSet { colorer() } }
    private var boutonsModifs: [String: UIButton] = [:]

    override var canBecomeFirstResponder: Bool { true }
    var hasText: Bool { true }
    var autocorrectionType: UITextAutocorrectionType = .no
    var autocapitalizationType: UITextAutocapitalizationType = .none
    var spellCheckingType: UITextSpellCheckingType = .no
    var smartQuotesType: UITextSmartQuotesType = .no
    var smartDashesType: UITextSmartDashesType = .no
    var keyboardAppearance: UIKeyboardAppearance = .dark

    override func resignFirstResponder() -> Bool {
        let r = super.resignFirstResponder()
        if r { modifs = []; ferme() }
        return r
    }

    func insertText(_ s: String) {
        if s == "\n" { frapper("entree") }
        else if s == "\t" { frapper("tab") }
        else if modifs.isEmpty { liaison?.texte(s) }
        else { for c in s { frapper(c == " " ? "espace" : String(c).lowercased()) } }
    }

    func deleteBackward() { frapper("retour") }

    private func frapper(_ k: String) {
        liaison?.touches(modifs + [k])
        modifs = []
    }

    private lazy var barre: UIView = {
        let fond = UIInputView(frame: CGRect(x: 0, y: 0, width: 320, height: 50), inputViewStyle: .keyboard)
        let pile = UIStackView()
        pile.spacing = 6
        func b(_ titre: String?, _ image: String?, _ label: String, _ f: @escaping () -> Void) -> UIButton {
            var c = UIButton.Configuration.gray()
            c.title = titre
            c.image = image.flatMap { UIImage(systemName: $0, withConfiguration: UIImage.SymbolConfiguration(pointSize: 15, weight: .medium)) }
            c.baseForegroundColor = .white
            c.contentInsets = .init(top: 8, leading: 13, bottom: 8, trailing: 13)
            let x = UIButton(configuration: c, primaryAction: UIAction { _ in UIDevice.current.playInputClick(); f() })
            x.accessibilityLabel = label
            pile.addArrangedSubview(x)
            return x
        }
        _ = b("Échap", nil, "Échap") { [weak self] in self?.frapper("echap") }
        _ = b("Tab", nil, "Tabulation") { [weak self] in self?.frapper("tab") }
        for (t, k) in [("Ctrl", "ctrl"), ("Alt", "alt"), ("Maj", "maj"), ("Win", "win")] {
            boutonsModifs[k] = b(t, nil, t) { [weak self] in
                guard let self else { return }
                // Win deux fois : la touche seule, qui ouvre le menu Démarrer
                if k == "win", modifs == ["win"] { modifs = []; liaison?.touches(["win"]); return }
                if modifs.contains(k) { modifs.removeAll { $0 == k } } else { modifs.append(k) }
            }
        }
        for (i, k, l) in [("arrow.left", "gauche", "Gauche"), ("arrow.up", "haut", "Haut"), ("arrow.down", "bas", "Bas"), ("arrow.right", "droite", "Droite")] {
            _ = b(nil, i, l) { [weak self] in self?.frapper(k) }
        }
        _ = b(nil, "doc.on.clipboard", "Coller le texte copié sur l'iPhone") { [weak self] in
            if let s = UIPasteboard.general.string { self?.liaison?.texte(String(s.prefix(2000))) }
        }
        _ = b("Suppr", nil, "Supprimer") { [weak self] in self?.frapper("suppr") }
        for (t, k) in [("Tout", "a"), ("Copier", "c"), ("Coller", "v"), ("Annuler", "z")] {
            _ = b(t, nil, t + " sur le PC") { [weak self] in self?.modifs = []; self?.liaison?.touches(["ctrl", k]) }
        }
        let defil = UIScrollView()
        defil.showsHorizontalScrollIndicator = false
        defil.addSubview(pile)
        var f = UIButton.Configuration.plain()
        f.image = UIImage(systemName: "keyboard.chevron.compact.down")
        f.baseForegroundColor = .white
        let fermer = UIButton(configuration: f, primaryAction: UIAction { [weak self] _ in _ = self?.resignFirstResponder() })
        fermer.accessibilityLabel = "Fermer le clavier"
        for v in [defil, fermer, pile] { v.translatesAutoresizingMaskIntoConstraints = false }
        fond.addSubview(defil); fond.addSubview(fermer)
        NSLayoutConstraint.activate([
            fermer.trailingAnchor.constraint(equalTo: fond.safeAreaLayoutGuide.trailingAnchor), fermer.centerYAnchor.constraint(equalTo: fond.centerYAnchor),
            fermer.widthAnchor.constraint(equalToConstant: 52), fermer.heightAnchor.constraint(equalToConstant: 44),
            defil.leadingAnchor.constraint(equalTo: fond.safeAreaLayoutGuide.leadingAnchor), defil.trailingAnchor.constraint(equalTo: fermer.leadingAnchor),
            defil.topAnchor.constraint(equalTo: fond.topAnchor), defil.bottomAnchor.constraint(equalTo: fond.bottomAnchor),
            pile.leadingAnchor.constraint(equalTo: defil.contentLayoutGuide.leadingAnchor, constant: 8),
            pile.trailingAnchor.constraint(equalTo: defil.contentLayoutGuide.trailingAnchor, constant: -8),
            pile.topAnchor.constraint(equalTo: defil.contentLayoutGuide.topAnchor), pile.bottomAnchor.constraint(equalTo: defil.contentLayoutGuide.bottomAnchor),
            pile.heightAnchor.constraint(equalTo: defil.frameLayoutGuide.heightAnchor, constant: -10),
            pile.centerYAnchor.constraint(equalTo: defil.frameLayoutGuide.centerYAnchor),
        ])
        return fond
    }()

    override var inputAccessoryView: UIView? { barre }

    private func colorer() {
        for (k, b) in boutonsModifs {
            b.configuration?.baseBackgroundColor = modifs.contains(k) ? UIColor(Couleur.ciel) : nil
            b.configuration?.baseForegroundColor = modifs.contains(k) ? .black : .white
        }
    }
}
