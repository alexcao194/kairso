import CoreLocation
import Foundation
import NetworkExtension

/// One location fix for attendance, plus the current Wi-Fi (needs the
/// Access Wi-Fi Information capability and location permission).
@MainActor
final class LocationProvider: NSObject, CLLocationManagerDelegate {
    static let shared = LocationProvider()
    private let manager = CLLocationManager()
    // Lists, not single slots: the status check and a check-in tap can ask at the same time,
    // and a replaced continuation would leave its caller (and the button's spinner) waiting forever.
    private var waiters: [CheckedContinuation<CLLocation?, Never>] = []
    private var authWaiters: [CheckedContinuation<Void, Never>] = []

    override init() {
        super.init()
        manager.delegate = self
        manager.desiredAccuracy = kCLLocationAccuracyNearestTenMeters
    }

    var authorized: Bool {
        [.authorizedWhenInUse, .authorizedAlways].contains(manager.authorizationStatus)
    }

    func requestPermission() async {
        guard manager.authorizationStatus == .notDetermined else { return }
        await withCheckedContinuation { c in
            authWaiters.append(c)
            if authWaiters.count == 1 { manager.requestWhenInUseAuthorization() }
        }
    }

    func current() async -> CLLocation? {
        await requestPermission()
        guard authorized else { return nil }
        return await withCheckedContinuation { c in
            waiters.append(c)
            if waiters.count == 1 { manager.requestLocation() }
        }
    }

    private func finish(_ loc: CLLocation?) {
        let pending = waiters
        waiters = []
        pending.forEach { $0.resume(returning: loc) }
    }

    nonisolated func locationManager(_ manager: CLLocationManager, didUpdateLocations locations: [CLLocation]) {
        let loc = locations.last
        Task { @MainActor in self.finish(loc) }
    }

    nonisolated func locationManager(_ manager: CLLocationManager, didFailWithError error: Error) {
        Task { @MainActor in self.finish(nil) }
    }

    nonisolated func locationManagerDidChangeAuthorization(_ manager: CLLocationManager) {
        Task { @MainActor in
            guard manager.authorizationStatus != .notDetermined else { return }
            let pending = self.authWaiters
            self.authWaiters = []
            pending.forEach { $0.resume() }
        }
    }

    /// Body for check-in/out and status: where the device is and which Wi-Fi it is on.
    func attendanceBody() async -> AttendanceCheckRequest {
        let loc = await current()
        let wifi = await NEHotspotNetwork.fetchCurrent()
        return AttendanceCheckRequest(
            latitude: loc?.coordinate.latitude, longitude: loc?.coordinate.longitude,
            wifiBSSID: wifi?.bssid, wifiSSID: wifi?.ssid
        )
    }
}
