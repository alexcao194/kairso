import CoreLocation
import Foundation
import NetworkExtension

/// One location fix for attendance, plus the current Wi-Fi (needs the
/// Access Wi-Fi Information capability and location permission).
@MainActor
final class LocationProvider: NSObject, CLLocationManagerDelegate {
    static let shared = LocationProvider()
    private let manager = CLLocationManager()
    private var continuation: CheckedContinuation<CLLocation?, Never>?
    private var authContinuation: CheckedContinuation<Void, Never>?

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
            authContinuation = c
            manager.requestWhenInUseAuthorization()
        }
    }

    func current() async -> CLLocation? {
        await requestPermission()
        guard authorized else { return nil }
        return await withCheckedContinuation { c in
            continuation = c
            manager.requestLocation()
        }
    }

    nonisolated func locationManager(_ manager: CLLocationManager, didUpdateLocations locations: [CLLocation]) {
        let loc = locations.last
        Task { @MainActor in self.continuation?.resume(returning: loc); self.continuation = nil }
    }

    nonisolated func locationManager(_ manager: CLLocationManager, didFailWithError error: Error) {
        Task { @MainActor in self.continuation?.resume(returning: nil); self.continuation = nil }
    }

    nonisolated func locationManagerDidChangeAuthorization(_ manager: CLLocationManager) {
        Task { @MainActor in
            if manager.authorizationStatus != .notDetermined { self.authContinuation?.resume(); self.authContinuation = nil }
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
