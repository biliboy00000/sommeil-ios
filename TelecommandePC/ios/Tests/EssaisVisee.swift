import XCTest
@testable import Telecommande

final class EssaisVisee: XCTestCase {
    private func d(_ l: Double, _ h: Double) -> Direction { Direction(lacet: l * .pi / 180, hauteur: h * .pi / 180) }

    func testCalibration() {
        var v = Visee()
        XCTAssertTrue(v.calibrer(hautGauche: d(170, 10), basDroite: d(-170, -2))) // passe par 180°
        for (dir, x, y) in [(d(170, 10), 0.1, 0.1), (d(-170, -2), 0.9, 0.9), (d(180, 4), 0.5, 0.5)] {
            let p = v.point(dir)
            XCTAssertEqual(p.x, x, accuracy: 0.001); XCTAssertEqual(p.y, y, accuracy: 0.001)
        }
        XCTAssertFalse(v.calibrer(hautGauche: d(5, 5), basDroite: d(5.5, 5)))
    }

    func testLacetInverse() { // le sens vient de la calibration, pas d'une convention
        var v = Visee()
        XCTAssertTrue(v.calibrer(hautGauche: d(15, 8), basDroite: d(-15, -8)))
        XCTAssertLessThan(v.point(d(10, 0)).x, 0.5)
    }

    func testPousserContreLeBord() {
        var v = Visee()
        XCTAssertTrue(v.calibrer(hautGauche: d(-12, 7), basDroite: d(12, -7)))
        XCTAssertEqual(v.point(d(60, 0)).x, 1)
        XCTAssertLessThan(v.point(d(52, 0)).x, 1) // revient tout de suite, sans refaire tout le chemin
    }

    func testFiltre() {
        var f = FiltreEuro()
        for i in 0..<200 { _ = f.filtrer(0.5 + (i % 2 == 0 ? 0.002 : -0.002), 0.01) }
        XCTAssertEqual(f.filtrer(0.5, 0.01), 0.5, accuracy: 0.0006)
        var y = 0.0
        for _ in 0..<12 { y = f.filtrer(0.9, 0.01) }
        XCTAssertGreaterThan(y, 0.85)
    }

    func testLien() {
        let a = Appairage(lien: "telecommandepc://relier?e=AbC-_&h=192.168.1.20%2C10.0.0.2&id=xy&k=cle&nom=PC+Salon&p=8775")
        XCTAssertEqual(a?.hotes, ["192.168.1.20", "10.0.0.2"]); XCTAssertEqual(a?.nom, "PC Salon")
        XCTAssertNil(Appairage(lien: "https://exemple.fr"))
    }
}
