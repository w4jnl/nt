// A conflict copy: when a note or an image changed on two devices, sync keeps the remote's version
// in place and the other one beside it, `<stem>.conflict-<host>-<YYYYMMDDTHHMMSS><ext>`
// (docs/format.md §3). SyncMenu lists them.
import Foundation

struct ConflictCopy: Identifiable, Equatable, Sendable {
    let path: String // the copy
    let original: String // the note or image it is a copy of
    let host: String // the device whose version the copy is
    let at: Date?
    var id: String { path }
    var isNote: Bool { path.hasSuffix(".md") }

    /// init reads the copy's name; nil when path is no conflict copy.
    init?(_ path: String) {
        let dir = (path as NSString).deletingLastPathComponent
        let name = (path as NSString).lastPathComponent
        // the last .conflict- counts, as in a copy of a copy; -2 is a second one of the same second
        guard let m = name.wholeMatch(of: /(.+)\.conflict-(.+)-(\d{8}T\d{6})(?:-\d+)?(\.[^.]+)?/) else { return nil }
        self.path = path
        original = (dir.isEmpty ? "" : dir + "/") + m.1 + (m.4 ?? "")
        host = String(m.2)
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyyMMdd'T'HHmmss"
        at = f.date(from: String(m.3))
    }

    /// when is the copy's time as a menu says it: today 09:41, 21 dec 09:41.
    func when(_ now: Date) -> String {
        guard let at else { return "" }
        let cal = Calendar.current
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "HH:mm"
        let time = f.string(from: at)
        if cal.isDate(at, inSameDayAs: now) { return "today " + time }
        f.dateFormat = cal.component(.year, from: at) == cal.component(.year, from: now) ? "d MMM" : "d MMM yyyy"
        return f.string(from: at).lowercased() + " " + time
    }
}
