// Agenda is what the Todos, Calendar, Weekly and Agents views show: the todos as nt lists them
// (`nt todo --all --json`), agent reports and journals read from their files, and a month laid out
// Monday first. Pure functions, so the tests run them without a repository.
import Foundation

/// Todo is one task line, as `nt todo --json` prints it; when is its date in words, as the
/// terminal browser shows it, and late says it is overdue.
struct Todo: Decodable, Identifiable, Equatable, Sendable {
    let rel: String
    let line: Int
    let done: Bool
    let text: String
    var due: String
    var started: String // the day work on it began; in progress while open
    var doneOn: String
    var when: String
    var late: Bool
    let section: String // the heading above it
    let para: Int // its paragraph in the section, from 0: a blank line in the file starts the next
    let hash: String // names its line as it was read; "" from an older nt

    var id: String { "\(rel):\(line)" }

    /// name is the todo as nt takes it: with the hash nt changes this todo or none, also when
    /// lines above it came or went since the list was read (docs/format.md §12).
    var name: String { hash.isEmpty ? id : "\(id)@\(hash)" }

    /// pinned says the todo is listed above the lists: open, and due some day or in progress.
    /// The other open ones are under their list and section, as the file has them.
    var pinned: Bool { !done && (!due.isEmpty || !started.isEmpty) }

    /// isList says the todo is in a todo.md, where nt adds new ones.
    var isList: Bool { (rel as NSString).lastPathComponent == "todo.md" }

    /// group names the list and section the todo is under, as the terminal browser's headings
    /// do: "work/shell · NA reimport", "todo.md · Inbox"; note is what to call a note that is
    /// no todo.md, its title.
    func group(_ note: String) -> String {
        let name = rel == "todo.md" ? rel : isList ? folder : note.isEmpty ? rel : note
        return section.isEmpty || section == name ? name : "\(name) · \(section)"
    }

    /// from names where a todo above the lists is, short: "storscan › NA reimport".
    func from(_ note: String) -> String {
        let name = rel == "todo.md" ? rel : isList ? (folder as NSString).lastPathComponent : note.isEmpty ? rel : note
        return section.isEmpty || section == name ? name : "\(name) › \(section)"
    }

    /// sameGroup says two todos are in one note, under one heading.
    func sameGroup(_ o: Todo) -> Bool { rel == o.rel && section == o.section }

    /// isTask reports a line that is a task, open or done, as nt reads one: a list marker, a
    /// space, `[ ]` or `[x]`. The note searches leave these lines out; Todos finds them.
    nonisolated static func isTask(_ line: String) -> Bool {
        var s = Substring(line.drop { $0 == " " || $0 == "\t" })
        if let c = s.first, "-*+".contains(c) {
            s = s.dropFirst()
        } else {
            let digits = s.prefix { $0.isASCII && $0.isNumber }
            guard !digits.isEmpty, digits.count <= 9, let c = s.dropFirst(digits.count).first, c == "." || c == ")" else { return false }
            s = s.dropFirst(digits.count + 1)
        }
        let gap = s.prefix { $0 == " " || $0 == "\t" }
        guard !gap.isEmpty else { return false }
        s = s.dropFirst(gap.count)
        guard s.hasPrefix("[ ]") || s.hasPrefix("[x]") || s.hasPrefix("[X]") else { return false }
        s = s.dropFirst(3)
        return s.isEmpty || s.first == " " || s.first == "\t"
    }

    /// inProgress: started and still open, as nt's in_progress says.
    var inProgress: Bool { !done && !started.isEmpty }

    enum CodingKeys: String, CodingKey {
        case rel, line, done, text, due, when, late, started, section, para, hash
        case doneOn = "done_on"
    }

    init(from d: any Decoder) throws {
        let c = try d.container(keyedBy: CodingKeys.self)
        rel = try c.decode(String.self, forKey: .rel)
        line = try c.decode(Int.self, forKey: .line)
        done = try c.decode(Bool.self, forKey: .done)
        text = try c.decode(String.self, forKey: .text)
        due = try c.decodeIfPresent(String.self, forKey: .due) ?? ""
        started = try c.decodeIfPresent(String.self, forKey: .started) ?? ""
        doneOn = try c.decodeIfPresent(String.self, forKey: .doneOn) ?? ""
        when = try c.decodeIfPresent(String.self, forKey: .when) ?? ""
        late = try c.decodeIfPresent(Bool.self, forKey: .late) ?? false
        section = try c.decodeIfPresent(String.self, forKey: .section) ?? ""
        para = try c.decodeIfPresent(Int.self, forKey: .para) ?? 0
        hash = try c.decodeIfPresent(String.self, forKey: .hash) ?? ""
    }

    struct List: Decodable {
        let todos: [Todo]
    }

    /// enabled says whether a note's task lines are todos (docs/format.md §12): a todo.md's by
    /// its name, any note's by `todos: true` in its frontmatter, a todo.md's not by `todos: false`.
    nonisolated static func enabled(_ rel: String, _ text: String) -> Bool {
        if let v = Agenda.frontmatter(text)["todos"] { return v == "true" }
        return (rel as NSString).lastPathComponent == "todo.md"
    }

    /// folder is the folder the todo's note is in, at any depth; "" at the root.
    var folder: String { (rel as NSString).deletingLastPathComponent }

    /// under says the todo is in folder or below it, as `nt todo <folder>` counts.
    func under(_ folder: String) -> Bool { folder.isEmpty || rel.hasPrefix(folder + "/") }

    /// scopes are what the Todos view can keep to besides every note: the folders with open
    /// todos, each counting everything under it: a top-level folder with any, a deeper one when
    /// its own notes have some; A to Z, a folder before what is under it; keep stays, even with
    /// none left open.
    static func scopes(_ todos: [Todo], keep: String = "") -> [(folder: String, open: Int)] {
        var per: [String: Int] = [:]
        var own: Set<String> = []
        for t in todos where !t.done && !t.folder.isEmpty {
            own.insert(t.folder)
            var f = t.folder
            while !f.isEmpty {
                per[f, default: 0] += 1
                f = (f as NSString).deletingLastPathComponent
            }
        }
        if !keep.isEmpty, per[keep] == nil {
            per[keep] = 0
            own.insert(keep)
        }
        let folders = per.keys.filter { own.contains($0) || !$0.contains("/") }
        return folders.sorted { $0.lowercased() < $1.lowercased() }.map { ($0, per[$0] ?? 0) }
    }
}

/// TodoPlace is where a new todo goes: a section of a folder's todo.md. Written as a folder
/// alone ("work") it is that list's Inbox.
struct TodoPlace: Hashable, Sendable, ExpressibleByStringLiteral {
    var folder = "" // whose todo.md; "" is the root's
    var section = "" // the heading it goes under; "" is Inbox
    var isNew = false // no heading has the name yet: nt makes the section

    init(folder: String = "", section: String = "", isNew: Bool = false) {
        self.folder = folder
        self.section = section
        self.isNew = isNew
    }

    init(stringLiteral value: String) {
        folder = value
    }

    /// file is the todo.md it is in.
    var file: String { (folder.isEmpty ? "" : folder + "/") + "todo.md" }

    /// name is the place as the lists' headings say it: "work/shell · NA reimport".
    var name: String { "\(folder.isEmpty ? "todo.md" : folder) · \(section.isEmpty ? "Inbox" : section)" }

    /// sections are the headings that hold todos in each folder's todo.md, besides Inbox, in the
    /// file's order.
    static func sections(_ todos: [Todo]) -> [String: [String]] {
        var out: [String: [String]] = [:]
        for t in todos.filter(\.isList).sorted(by: { $0.rel != $1.rel ? $0.rel < $1.rel : $0.line < $1.line })
            where !t.section.isEmpty && t.section != "Inbox" && out[t.folder]?.contains(t.section) != true {
            out[t.folder, default: []].append(t.section)
        }
        return out
    }

    /// lists are the places in the todo lists there are, the root's first, and in also's folders.
    static func lists(_ todos: [Todo], also: [String] = []) -> [TodoPlace] {
        let folders = Set(todos.filter(\.isList).map(\.folder)).union(also).subtracting([""])
        return all(in: folders.sorted { $0.lowercased() < $1.lowercased() }, sections: sections(todos))
    }

    /// all are the places there are: the root's list, then each folder's: its Inbox, then its
    /// other sections.
    static func all(in dirs: [String], sections: [String: [String]]) -> [TodoPlace] {
        ([""] + dirs).flatMap { d in [TodoPlace(folder: d)] + (sections[d] ?? []).map { TodoPlace(folder: d, section: $0) } }
    }
}

/// AgentReport is an agent session's report, from its frontmatter (docs/format.md §6).
struct AgentReport: Identifiable, Equatable, Sendable {
    let path: String
    var project = ""
    var summary = ""
    var status = ""
    var host = ""
    var agent = ""
    var created = ""
    var ended = ""
    var id: String { path }

    /// parse reads a report's frontmatter; nil when the file is not an agent report.
    nonisolated static func parse(_ text: String, path: String) -> AgentReport? {
        let fm = Agenda.frontmatter(text)
        guard fm["type"] == "agent-report" else { return nil }
        var r = AgentReport(path: path)
        r.project = fm["project"] ?? ""
        r.summary = fm["summary"] ?? ""
        r.status = fm["status"] ?? ""
        r.host = fm["host"] ?? ""
        r.agent = fm["agent"] ?? ""
        r.created = fm["created"] ?? ""
        r.ended = fm["ended"] ?? ""
        return r
    }

    /// state is the report's status as the design system draws it: glyph, word and tone.
    var state: (glyph: String, word: String, tone: Badge.Tone) {
        switch status {
        case "done": ("✓", ended.isEmpty ? "done" : "done " + Agenda.clock(ended), .ok)
        case "blocked": ("●", "blocked", .warn)
        case "failed": ("◆", "failed", .alert)
        case "abandoned": ("○", "abandoned", .muted)
        default: ("◐", "in progress", .accent)
        }
    }
}

/// LogLine is one line of a journal's ## Log: its time, when it has one, and its text.
struct LogLine: Equatable, Sendable {
    let time: String
    let text: String
}

/// CalendarDay is one cell of a month: its date, and whether it belongs to the month shown.
struct CalendarDay: Identifiable, Equatable, Sendable {
    let date: String // YYYY-MM-DD
    let day: Int
    let inMonth: Bool
    var id: String { date }
}

enum Agenda {
    nonisolated static let months = ["January", "February", "March", "April", "May", "June", "July",
                                     "August", "September", "October", "November", "December"]
    nonisolated static let weekdays = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"]

    /// frontmatter is the flat YAML at the top of a note, key by key, quotes taken off.
    nonisolated static func frontmatter(_ text: String) -> [String: String] {
        var out: [String: String] = [:]
        let lines = text.split(omittingEmptySubsequences: false, whereSeparator: \.isNewline)
        guard lines.first?.trimmingCharacters(in: .whitespaces) == "---" else { return out }
        for line in lines.dropFirst() {
            let l = line.trimmingCharacters(in: .whitespaces)
            if l == "---" { break }
            guard let colon = l.firstIndex(of: ":") else { continue }
            let key = String(l[..<colon])
            var value = l[l.index(after: colon)...].trimmingCharacters(in: .whitespaces)
            if value.count >= 2, let f = value.first, let b = value.last, f == b, f == "\"" || f == "'" {
                value = String(value.dropFirst().dropLast())
            }
            out[key] = value
        }
        return out
    }

    /// log is the lines of a journal's ## Log, markdown links read as their text.
    nonisolated static func log(_ text: String) -> [LogLine] {
        var out: [LogLine] = []
        var inLog = false
        for line in text.split(omittingEmptySubsequences: false, whereSeparator: \.isNewline) {
            if line.hasPrefix("## ") {
                inLog = line.dropFirst(3).trimmingCharacters(in: .whitespaces) == "Log"
                continue
            }
            guard inLog, line.hasPrefix("- ") else { continue }
            let item = String(line.dropFirst(2))
            if let m = item.wholeMatch(of: /(\d{1,2}:\d{2})\s+(.*)/) {
                out.append(LogLine(time: String(m.1), text: plain(String(m.2))))
            } else {
                out.append(LogLine(time: "", text: plain(item)))
            }
        }
        return out
    }

    /// plain is a line of markdown as it reads: links as their text, emphasis marks dropped.
    nonisolated static func plain(_ md: String) -> String {
        var s = md.replacing(/!?\[([^\]]*)\]\([^)]*\)/) { String($0.1) }
        s = s.replacing(/\*\*|__|`/, with: "")
        return s
    }

    /// instant is an RFC 3339 time as nt writes them (created, ended); nil when it is none.
    nonisolated static func instant(_ stamp: String) -> Date? {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f.date(from: stamp.replacing(/\.\d+/, with: "", maxReplacements: 1))
    }

    /// clock is the HH:MM of an RFC 3339 time.
    nonisolated static func clock(_ stamp: String) -> String {
        guard let t = stamp.firstMatch(of: /T(\d{2}:\d{2})/) else { return "" }
        return String(t.1)
    }

    /// month is the days to show for a month, Monday first, in whole weeks.
    nonisolated static func month(_ year: Int, _ month: Int) -> [CalendarDay] {
        var cal = Calendar(identifier: .gregorian)
        cal.firstWeekday = 2
        cal.timeZone = TimeZone(identifier: "UTC")!
        guard let first = cal.date(from: DateComponents(year: year, month: month, day: 1)),
              let count = cal.range(of: .day, in: .month, for: first)?.count else { return [] }
        let lead = (cal.component(.weekday, from: first) + 5) % 7 // days before it, from Monday
        let total = Int((Double(lead + count) / 7).rounded(.up)) * 7
        return (0..<total).compactMap { i in
            guard let d = cal.date(byAdding: .day, value: i - lead, to: first) else { return nil }
            let c = cal.dateComponents([.year, .month, .day], from: d)
            return CalendarDay(date: String(format: "%04d-%02d-%02d", c.year!, c.month!, c.day!), day: c.day!, inMonth: c.month == month)
        }
    }

    /// shift moves a YYYY-MM-DD date by days, or by months to the same day or the month's last.
    nonisolated static func shift(_ date: String, days: Int = 0, months: Int = 0) -> String {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(identifier: "UTC")!
        guard let p = parts(date), let d = cal.date(from: DateComponents(year: p.year, month: p.month, day: p.day)),
              let moved = cal.date(byAdding: DateComponents(month: months, day: days), to: d) else { return date }
        let c = cal.dateComponents([.year, .month, .day], from: moved)
        return String(format: "%04d-%02d-%02d", c.year!, c.month!, c.day!)
    }

    nonisolated static func parts(_ date: String) -> (year: Int, month: Int, day: Int)? {
        let p = date.split(separator: "-").compactMap { Int($0) }
        guard p.count == 3, (1...12).contains(p[1]) else { return nil }
        return (p[0], p[1], p[2])
    }

    /// long is a date as a heading says it: "Tuesday 27 October", with the year when it is not
    /// thisYear's.
    nonisolated static func long(_ date: String, thisYear: String = "") -> String {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = TimeZone(identifier: "UTC")!
        guard let p = parts(date), let d = cal.date(from: DateComponents(year: p.year, month: p.month, day: p.day)) else { return date }
        let s = "\(weekdays[cal.component(.weekday, from: d) - 1]) \(p.day) \(months[p.month - 1])"
        return String(p.year) == thisYear || thisYear.isEmpty ? s : "\(s) \(p.year)"
    }

    /// latestWeekly is the newest weekly digest among paths: <weekly>/GGGG/GGGG-Www.md, not a
    /// machine's summary (-<host>).
    nonisolated static func latestWeekly(_ paths: [String], folder: String) -> String? {
        paths.filter { p in
            p.hasPrefix(folder + "/") && (p as NSString).lastPathComponent.wholeMatch(of: /\d{4}-W\d{2}\.md/) != nil
        }.max()
    }

    /// agentDays are the days that have an agents folder, newest first: agents/YYYY/YYYY-MM-DD.
    nonisolated static func agentDays(_ dirs: [String], folder: String) -> [String] {
        dirs.compactMap { d -> String? in
            guard d.hasPrefix(folder + "/") else { return nil }
            let name = (d as NSString).lastPathComponent
            return name.wholeMatch(of: /\d{4}-\d{2}-\d{2}/) != nil ? name : nil
        }.sorted(by: >)
    }
}
