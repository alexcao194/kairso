import Foundation
import SwiftUI

/// Meeting minutes as they are being typed.
struct MeetingDraft: Codable, Equatable {
    var title = ""
    var date = dayKey(Date())
    var location = ""
    var summary = ""
    var projectId = ""
    var attendees: [MeetingParticipant] = []
    var recorders: [MeetingParticipant] = []
    var items: [MeetingItem] = []

    init() {}

    init(_ m: MeetingMinutesResponse) {
        title = m.title ?? ""
        if let d = m.meetingDate, d.count >= 10 { date = String(d.prefix(10)) }
        location = m.location ?? ""
        summary = m.summary ?? ""
        projectId = m.projectId ?? ""
        attendees = m.attendees ?? []
        recorders = m.recorders ?? []
        items = m.items ?? []
    }

    var isEmpty: Bool {
        title.isBlank && location.isBlank && summary.isBlank && attendees.isEmpty && recorders.isEmpty && items.allSatisfy(\.isBlankRow)
    }
    var hasIncompleteRow: Bool { items.contains { !$0.isBlankRow && ($0.content ?? "").isBlank } }

    /// What can be saved right now, trimmed the way the server does so the two compare equal. The server
    /// refuses an empty title and rows without content; while those are being typed, the last synced
    /// version stands in (a new row is left out) and the rest still gets saved.
    func savable(_ synced: MeetingDraft?) -> MeetingDraft {
        var out = self
        out.title = title.isBlank ? synced?.title ?? "" : title.trimmed
        out.location = location.trimmed
        out.summary = summary.trimmed
        out.attendees = Self.people(attendees)
        out.recorders = Self.people(recorders)
        out.items = items.compactMap { i in
            if i.isBlankRow { return nil }
            if (i.content ?? "").isBlank { return synced?.items.first { $0.id == i.id } }
            return i.normalized
        }
        return out
    }

    private static func people(_ ps: [MeetingParticipant]) -> [MeetingParticipant] {
        ps.filter { !($0.name ?? "").isBlank }.map { p in
            let name = (p.name ?? "").trimmed
            if let u = p.userId, !u.isEmpty { return MeetingParticipant(kind: .user, name: name, userId: u) }
            return MeetingParticipant(kind: .group, name: name)
        }
    }

    /// Only the changed fields, so saving one never rewrites what a colleague changed in another. Nil when nothing changed.
    func changes(from synced: MeetingDraft) -> UpdateMeetingMinutesRequest? {
        func changed<T: Equatable>(_ k: KeyPath<MeetingDraft, T>) -> T? { self[keyPath: k] == synced[keyPath: k] ? nil : self[keyPath: k] }
        let r = UpdateMeetingMinutesRequest(
            attendees: changed(\.attendees), items: changed(\.items), location: changed(\.location), meetingDate: changed(\.date),
            projectId: changed(\.projectId), recorders: changed(\.recorders), summary: changed(\.summary), title: changed(\.title))
        return r == UpdateMeetingMinutesRequest() ? nil : r
    }

    /// Three-way merge from `base`: untouched parts follow the server, edited parts stay exactly as typed.
    func merging(_ server: MeetingDraft, base: MeetingDraft) -> MeetingDraft {
        let mine = savable(base), theirs = server.savable(nil)
        var out = self
        func take<T: Equatable>(_ k: WritableKeyPath<MeetingDraft, T>) {
            if mine[keyPath: k] == base[keyPath: k], theirs[keyPath: k] != mine[keyPath: k] { out[keyPath: k] = theirs[keyPath: k] }
        }
        take(\.title); take(\.date); take(\.location); take(\.summary); take(\.attendees); take(\.recorders); take(\.projectId)
        out.items = Self.mergeItems(items, base.items, theirs.items)
        return out
    }

    private static func mergeItems(_ local: [MeetingItem], _ base: [MeetingItem], _ server: [MeetingItem]) -> [MeetingItem] {
        var merged: [MeetingItem] = []
        for l in local {
            let b = base.first { $0.id == l.id }
            let n = l.normalized
            guard let s = server.first(where: { $0.id == l.id }) else {
                // Gone on the server: drop it unless it is new here or was edited since.
                if b == nil || n != b { merged.append(l) }
                continue
            }
            var next = l
            if let b {
                func pick<T: Equatable>(_ k: WritableKeyPath<MeetingItem, T>) {
                    if n[keyPath: k] == b[keyPath: k], s[keyPath: k] != n[keyPath: k] { next[keyPath: k] = s[keyPath: k] }
                }
                pick(\.content); pick(\.module); pick(\.note); pick(\.priority); pick(\.section); pick(\.status); pick(\.tasks)
            }
            merged.append(next)
        }
        let here = Set(merged.map(\.id)), before = Set(base.map(\.id)), there = Set(server.map(\.id))
        merged += server.filter { !here.contains($0.id) && !before.contains($0.id) }
        return server.compactMap { s in merged.first { $0.id == s.id } } + merged.filter { !there.contains($0.id) }
    }
}

extension MeetingItem {
    var isBlankRow: Bool { (content ?? "").isBlank && (module ?? "").isBlank && (note ?? "").isBlank && (tasks ?? []).isEmpty }
    fileprivate var normalized: MeetingItem {
        MeetingItem(content: (content ?? "").trimmed, id: id, module: (module ?? "").trimmed, note: (note ?? "").trimmed, priority: priority == true,
                    section: section ?? .planned, status: status == .done ? .done : .open, tasks: tasks ?? [])
    }
}

private extension String {
    var trimmed: String { trimmingCharacters(in: .whitespacesAndNewlines) }
    var isBlank: Bool { trimmed.isEmpty }
}

/// Minutes that save themselves. Every change is kept on this device at once and sent to the server after
/// a short pause; leaving the screen sends what is left. New minutes are created as soon as they have a
/// title. Signed minutes are only saved on request: a signature must not end up under text that changed by itself.
@MainActor
final class MeetingEditing: ObservableObject {
    enum SaveState { case saved, pending, saving, failed }
    private struct Stored: Codable {
        var draft: MeetingDraft
        var base: MeetingDraft?
    }

    @Published private(set) var meetingId: String?
    @Published private(set) var meeting: MeetingMinutesResponse?
    @Published private(set) var loaded = false
    @Published private(set) var restored = false
    @Published private(set) var error: Error?
    @Published private var current = MeetingDraft()
    @Published private var base: MeetingDraft?
    @Published private var saving = false
    private var app: AppModel?
    private var wsId = ""
    private var userId = ""
    private var timer: Task<Void, Never>?
    private var running: Task<Bool, Never>?
    private var waitingSince: Date?
    private var visible = true
    private var deleted = false
    /// New-minutes drafts being created right now (the screen may already be closed).
    private static var creating: Set<String> = []

    /// Every change made on screen goes through here.
    var draft: MeetingDraft {
        get { current }
        set {
            guard newValue != current else { return }
            current = newValue
            persist()
            if signed { return }
            let since = waitingSince ?? Date()
            waitingSince = since
            // At least every few seconds, even while someone types without pausing.
            later(min(1, max(0, 5 - Date().timeIntervalSince(since))))
        }
    }

    var signed: Bool { !(meeting?.signatures ?? []).isEmpty }
    var pending: Bool {
        guard let base else { return !current.isEmpty }
        return current.savable(base).changes(from: base) != nil
    }
    var state: SaveState { saving ? .saving : !pending ? .saved : error != nil ? .failed : .pending }
    /// The typed text is only on this device.
    var localOnly: Bool { state == .failed || (pending && (signed || meetingId == nil)) }

    private var newKey: String { "meeting_draft.\(userId).new.\(wsId)" }
    private var key: String { meetingId.map { "meeting_draft.\(userId).\($0)" } ?? newKey }

    func start(app: AppModel, wsId: String, userId: String, meetingId: String?) {
        visible = true
        guard self.app == nil else { return }
        self.app = app
        self.wsId = wsId
        self.userId = userId
        self.meetingId = meetingId
        guard meetingId == nil else { return }
        if !Self.creating.contains(newKey), let s = stored() {
            current = s.draft
            restored = true
        }
        loaded = true
    }

    private func stored() -> Stored? {
        UserDefaults.standard.data(forKey: key).flatMap { try? JSONDecoder().decode(Stored.self, from: $0) }
    }

    /// Keep on this device whatever the server doesn't have yet.
    private func persist() {
        let keep = !deleted && (meetingId == nil ? !current.isEmpty : pending || current.hasIncompleteRow || current.title.isBlank)
        if keep, let d = try? JSONEncoder().encode(Stored(draft: current, base: base)) { UserDefaults.standard.set(d, forKey: key) }
        else { UserDefaults.standard.removeObject(forKey: key) }
    }

    private func later(_ seconds: Double) {
        timer?.cancel()
        timer = Task { [weak self] in
            try? await Task.sleep(nanoseconds: UInt64(seconds * 1_000_000_000))
            guard !Task.isCancelled, let self else { return }
            // Its own task: typing on cancels the timer, not a save under way.
            Task { await self.save() }
        }
    }

    /// Take in a server copy; `sent` is what we had just written when it is the answer to our own save.
    func receive(_ m: MeetingMinutesResponse, sent: MeetingDraft? = nil) {
        if let seen = parseDate(meeting?.updatedAt), let at = parseDate(m.updatedAt), at < seen { return }
        let server = MeetingDraft(m)
        let from = sent ?? base
        meeting = m
        if let from {
            let merged = current.merging(server, base: from)
            if merged != current { current = merged }
        } else {
            let kept = stored()
            if let kept, let b = kept.base { current = kept.draft.merging(server, base: b) } else { current = server }
            restored = kept != nil
        }
        base = server.savable(nil)
        loaded = true
        persist()
        if from == nil, pending, !signed { later(0) }
    }

    @discardableResult
    func save() async -> Bool {
        timer?.cancel()
        waitingSince = nil
        // One save at a time, so new minutes are never created twice.
        while let r = running { _ = await r.value }
        let t = Task { await write() }
        running = t
        let ok = await t.value
        return ok
    }

    private func write() async -> Bool {
        defer { saving = false; running = nil }
        guard let app else { return false }
        do {
            while !deleted {
                let body = current.savable(base)
                if let id = meetingId {
                    guard let base, let changes = body.changes(from: base) else { break }
                    saving = true
                    receive(try await app.api.updateMeeting(meetingId: id, body: changes), sent: body)
                } else {
                    if body.title.isEmpty { break }
                    saving = true
                    let key = newKey
                    Self.creating.insert(key)
                    defer { Self.creating.remove(key) }
                    let m = try await app.api.createMeeting(workspaceId: wsId, body: CreateMeetingMinutesRequest(
                        attendees: body.attendees, items: body.items, location: body.location, meetingDate: body.date,
                        projectId: body.projectId.isEmpty ? nil : body.projectId, recorders: body.recorders, summary: body.summary, title: body.title))
                    UserDefaults.standard.removeObject(forKey: key)
                    meetingId = m.id
                    receive(m, sent: body)
                }
                if !visible { app.realtime.invalidate(.meetings) }
            }
            error = nil
            return true
        } catch {
            self.error = error
            persist()
            let rejected = (error as? APIError).map { (400..<500).contains($0.status) } ?? false
            // A failed creation is not repeated by itself: it may have gone through before the connection dropped.
            if visible, !rejected, meetingId != nil { later(8) }
            return false
        }
    }

    /// Send what is left without waiting for the pause.
    func flush() { if !signed, pending { Task { await save() } } }

    func leave() {
        visible = false
        timer?.cancel()
        flush()
        if meetingId != nil { app?.realtime.invalidate(.meetings) }
    }

    /// Drop what the server doesn't have.
    func discard() {
        timer?.cancel()
        current = meeting.map(MeetingDraft.init) ?? MeetingDraft()
        error = nil
        restored = false
        persist()
    }

    /// The minutes were deleted: nothing left to save.
    func forget() {
        deleted = true
        discard()
    }
}
