import Foundation

/// An API call that failed; `message` is the server's error text when it sent one.
struct APIError: LocalizedError {
    let status: Int
    let message: String
    var errorDescription: String? { message }
}

/// Body placeholder for requests without one.
struct Empty: Codable, Sendable {}

/// Any JSON value (free-form objects such as notification data).
enum JSONValue: Codable, Hashable, Sendable {
    case string(String), number(Double), bool(Bool), object([String: JSONValue]), array([JSONValue]), null

    init(from decoder: Decoder) throws {
        let c = try decoder.singleValueContainer()
        if c.decodeNil() { self = .null }
        else if let v = try? c.decode(Bool.self) { self = .bool(v) }
        else if let v = try? c.decode(Double.self) { self = .number(v) }
        else if let v = try? c.decode(String.self) { self = .string(v) }
        else if let v = try? c.decode([JSONValue].self) { self = .array(v) }
        else { self = .object(try c.decode([String: JSONValue].self)) }
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.singleValueContainer()
        switch self {
        case .string(let v): try c.encode(v)
        case .number(let v): try c.encode(v)
        case .bool(let v): try c.encode(v)
        case .object(let v): try c.encode(v)
        case .array(let v): try c.encode(v)
        case .null: try c.encodeNil()
        }
    }

    /// Text form of scalars (notification data is a string map).
    var text: String? {
        switch self {
        case .string(let v): return v
        case .number(let v): return v == v.rounded() ? String(Int(v)) : String(v)
        case .bool(let v): return String(v)
        default: return nil
        }
    }
}

/// Percent-encode one path segment.
func seg(_ value: String) -> String {
    var allowed = CharacterSet.urlPathAllowed
    allowed.remove(charactersIn: "/?#")
    return value.addingPercentEncoding(withAllowedCharacters: allowed) ?? value
}

/// Query value → string (nil and empty strings are dropped).
func qv(_ value: Any?) -> String? {
    switch value {
    case nil: return nil
    case let s as String: return s.isEmpty ? nil : s
    case let b as Bool: return b ? "true" : "false"
    case let i as Int: return String(i)
    case let d as Double: return String(d)
    case let a as [String]: return a.joined(separator: ",")
    default: return "\(value!)"
    }
}

/// Talks to the Kairso REST API through the web app's signing proxy
/// (`<server>/api/proxy/...`), so the HMAC app secret never ships in the app.
/// Adds the bearer token and refreshes it before it expires or after a 401.
final class APIClient: @unchecked Sendable {
    let credentials: Credentials
    let session: URLSession
    let connId = UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
    private let refresher = Refresher()

    let decoder = JSONDecoder()
    let encoder: JSONEncoder = {
        let e = JSONEncoder()
        return e
    }()

    init(credentials: Credentials) {
        self.credentials = credentials
        let cfg = URLSessionConfiguration.default
        cfg.timeoutIntervalForRequest = 60
        session = URLSession(configuration: cfg)
    }

    func url(_ path: String, query: [(String, String?)] = []) -> URL {
        var c = URLComponents(string: credentials.serverURL.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + "/api/proxy" + path)!
        let items = query.compactMap { k, v in v.map { URLQueryItem(name: k, value: $0) } }
        if !items.isEmpty { c.queryItems = items }
        return c.url!
    }

    func send<T: Decodable, B: Encodable>(_ method: String, _ path: String, query: [(String, String?)], body: B?) async throws -> T {
        let data = try await execute(method, path, query: query, body: body.map { try encoder.encode($0) })
        if T.self == Empty.self { return Empty() as! T }
        return try decoder.decode(T.self, from: data.isEmpty ? Data("null".utf8) : data)
    }

    func sendVoid<B: Encodable>(_ method: String, _ path: String, query: [(String, String?)], body: B?) async throws {
        _ = try await execute(method, path, query: query, body: body.map { try encoder.encode($0) })
    }

    func sendData<B: Encodable>(_ method: String, _ path: String, query: [(String, String?)], body: B?) async throws -> Data {
        try await execute(method, path, query: query, body: body.map { try encoder.encode($0) })
    }

    /// PATCH/PUT with a hand-built body, for fields that must be sent as `null` to clear them.
    func sendRaw(_ method: String, _ path: String, body: [String: JSONValue]) async throws {
        _ = try await execute(method, path, query: [], body: try encoder.encode(body))
    }

    /// Upload bytes to a presigned object-storage URL (no auth, no proxy).
    func uploadToPresigned(_ urlString: String, method: String?, data: Data, contentType: String, fileName: String) async throws {
        guard let u = URL(string: urlString) else { throw APIError(status: 0, message: "Bad upload URL") }
        var req = URLRequest(url: u)
        req.httpMethod = (method?.isEmpty == false ? method : nil) ?? "PUT"
        req.setValue(contentType, forHTTPHeaderField: "Content-Type")
        let ascii = String(fileName.replacingOccurrences(of: "\"", with: "'").unicodeScalars.map { $0.isASCII && $0.value >= 0x20 ? Character($0) : "_" })
        req.setValue("inline; filename=\"\(ascii)\"; filename*=UTF-8''\(seg(fileName))", forHTTPHeaderField: "Content-Disposition")
        let (_, resp) = try await session.upload(for: req, from: data)
        let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
        if !(200..<300).contains(code) { throw APIError(status: code, message: "Upload failed (\(code))") }
    }

    func download(_ urlString: String) async throws -> Data {
        guard let u = URL(string: urlString) else { throw APIError(status: 0, message: "Bad URL") }
        let (data, resp) = try await session.data(from: u)
        let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
        if !(200..<300).contains(code) { throw APIError(status: code, message: "Download failed (\(code))") }
        return data
    }

    private func execute(_ method: String, _ path: String, query: [(String, String?)], body: Data?, retried: Bool = false) async throws -> Data {
        // Sign-in calls need no session; these two act on the signed-in account.
        let needsSession = path == "/v1/auth/account" || path == "/v1/auth/password/change"
        let isAuthCall = (path.hasPrefix("/v1/auth/") && !needsSession) || path.hasPrefix("/public/")
        var bearer: String?
        if !isAuthCall {
            if let key = credentials.apiKey {
                bearer = key
            } else if let token = credentials.accessToken {
                bearer = Self.isExpired(token) ? try await refresh(stale: token) : token
            } else {
                throw APIError(status: 401, message: "Not signed in")
            }
        }
        var req = URLRequest(url: url(path, query: query))
        req.httpMethod = method
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        req.setValue(Locale.current.languageCode ?? "en", forHTTPHeaderField: "Accept-Language")
        req.setValue(connId, forHTTPHeaderField: "X-Conn-Id")
        if let bearer { req.setValue("Bearer \(bearer)", forHTTPHeaderField: "Authorization") }
        if let body {
            req.httpBody = body
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        } else if ["POST", "PUT", "PATCH"].contains(method) {
            req.httpBody = Data("{}".utf8)
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        let (data, resp) = try await session.data(for: req)
        let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
        if code == 401, !isAuthCall, !retried, credentials.apiKey == nil {
            _ = try await refresh(stale: bearer ?? "", force: true)
            return try await execute(method, path, query: query, body: body, retried: true)
        }
        guard (200..<300).contains(code) else {
            let msg = (try? JSONDecoder().decode([String: String].self, from: data))?["error"]
                ?? String(data: data.prefix(200), encoding: .utf8).flatMap { $0.isEmpty ? nil : $0 } ?? "HTTP \(code)"
            if code == 401, !isAuthCall { credentials.signalExpired() }
            throw APIError(status: code, message: msg)
        }
        return data
    }

    /// Exchange the refresh token for a new pair; concurrent callers share one refresh.
    private func refresh(stale: String, force: Bool = false) async throws -> String {
        try await refresher.run { [self] in
            if let now = credentials.accessToken, now != stale, !Self.isExpired(now) { return now }
            if !force, let now = credentials.accessToken, !Self.isExpired(now) { return now }
            guard let rt = credentials.refreshToken else {
                credentials.signalExpired()
                throw APIError(status: 401, message: "Session expired")
            }
            var req = URLRequest(url: url("/v1/auth/refresh"))
            req.httpMethod = "POST"
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try JSONEncoder().encode(RefreshRequest(refreshToken: rt))
            let (data, resp) = try await session.data(for: req)
            guard (resp as? HTTPURLResponse)?.statusCode == 200,
                  let t = try? JSONDecoder().decode(TokenResponse.self, from: data), let access = t.accessToken else {
                credentials.signalExpired()
                throw APIError(status: 401, message: "Session expired")
            }
            credentials.setTokens(access: access, refresh: t.refreshToken ?? rt)
            return access
        }
    }

    static func isExpired(_ token: String, skew: TimeInterval = 30) -> Bool {
        let parts = token.split(separator: ".")
        guard parts.count == 3 else { return true }
        var b64 = String(parts[1]).replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        while b64.count % 4 != 0 { b64 += "=" }
        guard let d = Data(base64Encoded: b64),
              let obj = try? JSONSerialization.jsonObject(with: d) as? [String: Any] else { return true }
        guard let exp = obj["exp"] as? Double else { return false }
        return Date().timeIntervalSince1970 + skew >= exp
    }
}

/// Serializes token refreshes.
private actor Refresher {
    private var task: Task<String, Error>?
    func run(_ work: @escaping @Sendable () async throws -> String) async throws -> String {
        if let task { return try await task.value }
        let t = Task { try await work() }
        task = t
        defer { task = nil }
        return try await t.value
    }
}
