import Combine
import Foundation

/// Data areas a screen can depend on. A realtime event invalidates the areas
/// it touches and every screen that loaded one of them refetches.
enum Topic: String {
    case tasks, comments, projects, modules, meetings, members, workspaces, resources, me
    case performance, attendance, schedules, notifications, labels, files, quotes, feedback, settings
    case roles, orgChart, office, payroll
}

private let eventTopics: [(String, Set<Topic>)] = [
    ("task_label.", [.labels, .tasks]),
    ("task.comment", [.comments, .tasks]),
    ("task.", [.tasks, .projects, .modules]),
    ("project.member", [.members, .projects]),
    ("project.", [.projects, .resources]),
    ("module.", [.modules, .projects]),
    ("meeting.", [.meetings]),
    ("workspace.member", [.members, .workspaces]),
    ("workspace.", [.workspaces, .resources, .members]),
    ("user.", [.me, .members]),
    ("initiative.", [.performance]),
    ("late_log.", [.performance]),
    ("feedback.", [.performance]),
    ("attitude.", [.performance]),
    ("kpi_settings.", [.performance]),
    ("kpi_sheet.", [.performance, .payroll]),
    ("payroll.", [.payroll]),
    ("attendance_correction_request.", [.attendance]),
    ("attendance_settings.", [.attendance]),
    ("attendance.", [.attendance, .payroll]),
    ("work_schedule.", [.schedules, .attendance, .payroll]),
    ("work_week.", [.schedules]),
    ("notification.", [.notifications]),
    // Custom roles add permissions, so they also refresh what the user may do (me) and member lists.
    ("org.role", [.roles, .members, .me]),
    ("org.chart", [.orgChart, .performance]),
    ("office.", [.office]),
]

func topics(forEvent type: String) -> Set<Topic> {
    eventTopics.first { type.hasPrefix($0.0) }?.1 ?? []
}

/// Keeps one WebSocket to `/ws` open while signed in and republishes invalidations.
@MainActor
final class Realtime {
    let invalidations = PassthroughSubject<Set<Topic>, Never>()
    private let credentials: Credentials
    private let connId: String
    var workspaceId: String?
    private var loop: Task<Void, Never>?
    private var socket: URLSessionWebSocketTask?

    init(credentials: Credentials, connId: String) {
        self.credentials = credentials
        self.connId = connId
    }

    func invalidate(_ topics: Topic...) { invalidations.send(Set(topics)) }

    func start() {
        guard loop == nil else { return }
        loop = Task { [weak self] in
            let delays: [UInt64] = [1, 2, 5, 10, 30]
            var attempt = 0
            while !Task.isCancelled {
                guard let self else { return }
                guard let token = self.credentials.accessToken else {
                    try? await Task.sleep(nanoseconds: 2_000_000_000); continue
                }
                let host = self.credentials.serverURL.replacingOccurrences(of: "https://", with: "wss://").replacingOccurrences(of: "http://", with: "ws://")
                var c = URLComponents(string: host + "/ws")!
                c.queryItems = [URLQueryItem(name: "token", value: token), URLQueryItem(name: "connId", value: self.connId)]
                let ws = URLSession.shared.webSocketTask(with: c.url!)
                self.socket = ws
                ws.resume()
                var opened = false
                while !Task.isCancelled {
                    guard let msg = try? await ws.receive() else { break }
                    if !opened { opened = true; attempt = 0; self.invalidations.send([.notifications, .tasks, .comments]) }
                    if case .string(let text) = msg { self.handle(text) }
                }
                ws.cancel(with: .goingAway, reason: nil)
                try? await Task.sleep(nanoseconds: delays[min(attempt, delays.count - 1)] * 1_000_000_000)
                attempt += 1
            }
        }
    }

    func stop() {
        loop?.cancel()
        loop = nil
        socket?.cancel(with: .goingAway, reason: nil)
        socket = nil
    }

    private func handle(_ text: String) {
        guard let d = text.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: d) as? [String: Any],
              let type = obj["type"] as? String else { return }
        if let ws = obj["workspaceId"] as? String, let current = workspaceId, ws != current { return }
        let t = topics(forEvent: type)
        if !t.isEmpty { invalidations.send(t) }
    }
}
