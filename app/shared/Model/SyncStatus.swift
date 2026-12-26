// The last sync's outcome, as nt sync writes it to status.json in its state folder, and the
// glyph and word the sidebar shows for it (docs/design-system/README.md, Colour).
import Foundation

struct SyncStatus: Codable, Sendable, Equatable {
    let state: String
    var ahead: Int = 0
    var conflicts: [String]? = nil
    var message: String? = nil
    let at: Date
    var lastSynced: Date? = nil // when a sync last left nothing to fetch or push

    enum CodingKeys: String, CodingKey {
        case state, ahead, conflicts, message, at
        case lastSynced = "last_synced"
    }

    init(state: String, ahead: Int = 0, conflicts: [String]? = nil, message: String? = nil, at: Date, lastSynced: Date? = nil) {
        self.state = state
        self.ahead = ahead
        self.conflicts = conflicts
        self.message = message
        self.at = at
        self.lastSynced = lastSynced
    }

    /// Fields an older or newer nt leaves out take their zero value.
    init(from decoder: any Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        state = try c.decode(String.self, forKey: .state)
        ahead = try c.decodeIfPresent(Int.self, forKey: .ahead) ?? 0
        conflicts = try c.decodeIfPresent([String].self, forKey: .conflicts)
        message = try c.decodeIfPresent(String.self, forKey: .message)
        at = try c.decode(Date.self, forKey: .at)
        lastSynced = try c.decodeIfPresent(Date.self, forKey: .lastSynced)
    }

    /// read reads status.json in the state folder; nil when sync has not run yet.
    nonisolated static func read(stateDir: String) -> SyncStatus? {
        let url = URL(filePath: stateDir).appending(path: "status.json")
        guard let data = try? Data(contentsOf: url) else { return nil }
        return decode(data)
    }

    nonisolated static func decode(_ data: Data) -> SyncStatus? {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .custom { dec in
            let s = try dec.singleValueContainer().decode(String.self)
            // Go writes up to nine digits of a second, which ISO8601DateFormatter does not read;
            // the whole second is enough here.
            let whole = s.replacing(/\.\d+/, with: "", maxReplacements: 1)
            let f = ISO8601DateFormatter()
            f.formatOptions = [.withInternetDateTime]
            if let date = f.date(from: whole) { return date }
            throw DecodingError.dataCorrupted(.init(codingPath: dec.codingPath, debugDescription: "not a time: \(s)"))
        }
        return try? d.decode(SyncStatus.self, from: data)
    }
}

/// Badge is a state as the person reads it: a glyph, a word and the token that colours them.
struct Badge: Equatable, Sendable {
    enum Tone: Sendable { case ok, accent, muted, warn, alert, faint }
    let glyph: String
    let word: String
    let tone: Tone
    var detail: String = ""
    /// reason is the line under the word, for a state that needs looking at: why, or how long
    /// ago the notes were last synced.
    var reason: String = ""

    /// launched is when the app started: the sidebar badge's timeline counts from it, a schedule
    /// that stays the same on every update. The menu bar has no timeline at all (MenuClock).
    static let launched = Date()

    /// of is the sidebar's sync badge, as the terminal browser shows it.
    nonisolated static func of(_ st: SyncStatus?, syncing: Bool, now: Date) -> Badge {
        if syncing { return Badge(glyph: "◐", word: "syncing", tone: .accent) }
        guard let st else { return Badge(glyph: "·", word: "not synced yet", tone: .faint) }
        var b: Badge
        switch st.state {
        case "synced": b = Badge(glyph: "●", word: "synced", tone: .ok)
        case "local": b = Badge(glyph: "●", word: "local", tone: .ok)
        case "unpushed": b = Badge(glyph: "↑\(st.ahead)", word: "unpushed", tone: .muted)
        case "waiting": b = Badge(glyph: "·", word: "waiting", tone: .muted) // for the editor to close
        case "auth": b = Badge(glyph: "◆", word: "key refused", tone: .alert)
        case "offline": b = Badge(glyph: "◌", word: "offline", tone: .warn)
        case "conflict":
            let n = st.conflicts?.count ?? 0
            b = Badge(glyph: "◆", word: n == 1 ? "1 conflict" : "\(n) conflicts", tone: .alert)
        default: b = Badge(glyph: "◆", word: "sync error", tone: .alert)
        }
        let age = now.timeIntervalSince(st.at)
        // more than a day without a sync is said, whatever the state
        let stale = st.state == "local" || st.state == "synced" ? nil : st.lastSynced.map { now.timeIntervalSince($0) }.flatMap { $0 > 86400 ? "last synced " + ago($0) : nil }
        let when = stale ?? (age > 600 && !["error", "auth"].contains(st.state) ? ago(age) : "")
        // nt's message begins with the state's word, which the badge has said
        var why = st.message ?? ""
        if why.hasPrefix(st.state + ": ") { why = String(why.dropFirst(st.state.count + 2)) }
        b.detail = [when, why].filter { !$0.isEmpty }.joined(separator: " · ")
        let looks = b.tone == .warn || b.tone == .alert
        b.reason = [stale ?? "", looks ? why : ""].filter { !$0.isEmpty }.joined(separator: " · ")
        return b
    }

    nonisolated static func ago(_ seconds: TimeInterval) -> String {
        switch seconds {
        case ..<3600: "\(Int(seconds / 60))m ago"
        case ..<(48 * 3600): "\(Int(seconds / 3600))h ago"
        default: "\(Int(seconds / 86400))d ago"
        }
    }
}
