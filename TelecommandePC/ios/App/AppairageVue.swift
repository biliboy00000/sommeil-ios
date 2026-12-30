import AVFoundation
import SwiftUI
import VisionKit

struct AccueilAppairage: View {
    @EnvironmentObject private var liaison: Liaison
    @ObservedObject var recherche: Recherche
    @State private var scanner = false
    @State private var parCode = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Spacer()
            Image(systemName: "qrcode.viewfinder").font(.system(size: 76, weight: .light)).foregroundStyle(Couleur.ciel)
            Text("Relie ton PC").font(.largeTitle.bold()).padding(.top, 26)
            Text("Ouvre Télécommande PC sur l'ordinateur : un QR code s'affiche. L'iPhone doit être sur le même Wi-Fi.")
                .font(.body).foregroundStyle(Couleur.doux).padding(.top, 8)
            Spacer()
            Button { Task { await scannerCode() } } label: {
                Text("Scanner le QR code").font(.headline).foregroundStyle(.black).frame(maxWidth: .infinity).frame(height: 56)
                    .background(Couleur.texte, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
            }
            Button { parCode = true } label: { Text("Utiliser un code").font(.headline).frame(maxWidth: .infinity).frame(height: 56) }
        }
        .buttonStyle(Enfonce())
        .padding(24)
        .background(Couleur.fond.ignoresSafeArea())
        .foregroundStyle(Couleur.texte)
        .sheet(isPresented: $parCode) { CodeVue(recherche: recherche).presentationBackground(Couleur.fond) }
        .sheet(isPresented: $scanner) {
            Scanner { t in
                guard scanner, let a = Appairage(lien: t) else { return }
                scanner = false
                Vibre.succes()
                liaison.relier(a)
            }
            .ignoresSafeArea()
            .overlay(alignment: .top) {
                Text("Vise le QR code affiché par le PC").font(.subheadline.weight(.medium)).padding(.horizontal, 18).padding(.vertical, 11)
                    .background(.ultraThinMaterial, in: Capsule()).padding(.top, 22)
            }
        }
    }

    private func scannerCode() async {
        guard DataScannerViewController.isSupported else { parCode = true; return }
        guard await AVCaptureDevice.requestAccess(for: .video) else {
            liaison.message = "L'accès à l'appareil photo est refusé. Autorise-le dans Réglages, ou utilise un code."
            return
        }
        scanner = true
    }
}

private struct CodeVue: View {
    @EnvironmentObject private var liaison: Liaison
    @ObservedObject var recherche: Recherche
    @Environment(\.dismiss) private var fermer
    @State private var choisi: Recherche.PC?
    @State private var code = ""
    @State private var souci: String?
    @State private var enCours = false

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    if recherche.pcs.isEmpty { HStack(spacing: 12) { ProgressView(); Text("Recherche sur le Wi-Fi…").foregroundStyle(Couleur.doux) } }
                    ForEach(recherche.pcs) { p in
                        Button { choisi = p } label: {
                            HStack { Label(p.nom, systemImage: "desktopcomputer"); Spacer(); if choisi == p { Image(systemName: "checkmark").foregroundStyle(Couleur.ciel) } }
                        }
                        .foregroundStyle(Couleur.texte)
                    }
                } header: { Text("PC trouvés") } footer: { Text("Rien n'apparaît ? Vérifie que Télécommande PC est ouvert et que Windows l'autorise sur le réseau.") }
                Section("Code affiché sur le PC") {
                    TextField("000000", text: $code).keyboardType(.numberPad).font(.title2.monospacedDigit())
                        .onChange(of: code) { _, c in code = String(c.filter(\.isNumber).prefix(6)) }
                    if let souci { Text(souci).foregroundStyle(Couleur.rouge) }
                }
            }
            .scrollContentBackground(.hidden)
            .navigationTitle("Utiliser un code")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button("Annuler") { fermer() } }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Relier") {
                        guard let p = choisi ?? recherche.pcs.first else { return }
                        enCours = true
                        Task {
                            do { try await liaison.relier(pc: p, code: code); fermer() } catch { souci = error.localizedDescription }
                            enCours = false
                        }
                    }
                    .disabled(code.count != 6 || recherche.pcs.isEmpty || enCours)
                }
            }
        }
        .onAppear { recherche.demarrer() }
        .onChange(of: recherche.pcs) { _, l in if choisi == nil { choisi = l.first } }
    }
}

private struct Scanner: UIViewControllerRepresentable {
    let trouve: (String) -> Void

    final class Coordinateur: NSObject, DataScannerViewControllerDelegate {
        let trouve: (String) -> Void
        init(_ t: @escaping (String) -> Void) { trouve = t }
        func dataScanner(_ s: DataScannerViewController, didAdd l: [RecognizedItem], allItems: [RecognizedItem]) {
            for case .barcode(let b) in l { if let t = b.payloadStringValue { trouve(t) } }
        }
    }

    func makeCoordinator() -> Coordinateur { Coordinateur(trouve) }
    func makeUIViewController(context: Context) -> DataScannerViewController {
        let v = DataScannerViewController(recognizedDataTypes: [.barcode(symbologies: [.qr])], isHighlightingEnabled: true)
        v.delegate = context.coordinator
        return v
    }
    func updateUIViewController(_ v: DataScannerViewController, context: Context) { if !v.isScanning { try? v.startScanning() } }
}
