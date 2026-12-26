// The app's logic without a window: the index nt prints, the sidebar's tree, the sync badge,
// Open's matching, links, and the design system's colours.
import Foundation
import Testing

@testable import Nt

/// repo is this checkout, found from this file: app/macos/NtTests/ModelTests.swift.
private let repo = URL(filePath: #filePath).deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()

private let indexJSON = """
    {
      "root": "/Users/me/notes",
      "state": "/Users/me/.local/state/nt",
      "day": "2026-10-27",
      "pins": ["homelab", "work"],
      "folders": {"daily": "daily", "agents": "agents", "weekly": "weekly"},
      "dirs": ["agents", "daily", "daily/2025", "daily/2026", "homelab", "homelab/assets", "reading", "work", "work/old"],
      "notes": [
        {"path": "README.md", "title": "Notes"},
        {"path": "daily/2025/2025-12-31.md", "title": "Wednesday 31 December 2025"},
        {"path": "daily/2026/2026-10-27.md", "title": "Tuesday 27 October 2026"},
        {"path": "homelab/2026-10-21-nas-setup.md", "title": "NAS setup"},
        {"path": "homelab/2026-10-24-home-network.md", "title": "Home network"},
        {"path": "work/2025-03-02-q1.md", "title": "Q1 planning"}
      ],
      "back": {"homelab/2026-10-21-nas-setup.md": ["daily/2026/2026-10-27.md", "homelab/2026-10-24-home-network.md"]}
    }
    """

private func index() throws -> RepoIndex {
    try JSONDecoder().decode(RepoIndex.self, from: Data(indexJSON.utf8))
}

@Suite struct IndexTests {
    @Test func decodesWhatNtPrints() throws {
        let ix = try index()
        #expect(ix.title("homelab/2026-10-21-nas-setup.md") == "NAS setup")
        #expect(ix.title("gone/2026-01-01-x.md") == "2026-01-01-x.md")
        #expect(ix.back["homelab/2026-10-21-nas-setup.md"]?.count == 2)
    }

    @Test func aNoteSaysWhenItChangedAndFromWhere() throws {
        let json = """
            {"root": "/r", "state": "/s", "day": "2026-11-03", "pins": [], "folders": {"daily": "daily", "agents": "agents", "weekly": "weekly"},
             "dirs": ["work"], "notes": [
               {"path": "work/a.md", "title": "a", "changed": "2026-11-03T10:00:00+01:00", "by": "macbook"},
               {"path": "work/b.md", "title": "b", "changed": "2026-10-24T10:00:00+02:00"},
               {"path": "work/c.md", "title": "c"}], "back": {}}
            """
        let ix = try JSONDecoder().decode(RepoIndex.self, from: Data(json.utf8))
        #expect(ix.notes[0].changed == "2026-11-03T10:00:00+01:00" && ix.notes[0].by == "macbook")
        #expect(ix.notes[1].by == nil && ix.notes[2].changed == nil)
        let now = ISO8601DateFormatter().date(from: "2026-11-03T12:00:00+01:00")!
        #expect(Workspace.changedWords(at: "2026-11-03T10:00:00+01:00", by: "macbook", now: now) == "changed 2h ago · macbook")
        #expect(Workspace.changedWords(at: "2026-11-03T11:55:00+01:00", by: "iphone", now: now) == "changed 5m ago · iphone")
        #expect(Workspace.changedWords(at: "2026-11-03T11:59:30+01:00", by: "iphone", now: now) == "changed just now · iphone")
        #expect(Workspace.changedWords(at: "2026-10-24T10:00:00+02:00", by: nil, now: now) == "changed 24 oct", "a commit nt did not make names no host")
        #expect(Workspace.changedWords(at: "2025-10-24T10:00:00+02:00", by: "", now: now) == "changed 24 oct 2025")
        #expect(Workspace.changedWords(at: "not a time", by: "x", now: now) == nil)
    }

    @Test func agentReportsShowTheirHost() {
        #expect(SidebarTree.reportHost("agents/2026/2026-10-28/work--copilot-cli--vuln-remediation--43fbe292.md", agents: "agents") == "work")
        #expect(SidebarTree.reportHost("agents/2026/2026-10-27/jaromac--claude-code--flok--f0ceca08.md", agents: "agents") == "jaromac")
        #expect(SidebarTree.reportHost("agents/2026/2026-10-28/README.md", agents: "agents") == nil)
        #expect(SidebarTree.reportHost("work/jaromac--claude-code--flok--f0ceca08.md", agents: "agents") == nil)
    }

    @Test func treePinsFirstNewestFirstWithoutAssets() throws {
        let tree = SidebarTree.build(try index(), thisYear: "2026")
        #expect(tree.pinned.map(\.id) == ["homelab", "work"])
        #expect(tree.rest.map(\.id) == ["agents", "daily", "reading"])
        #expect(tree.rootNotes.map(\.name) == ["Notes"])
        let homelab = tree.pinned[0].children ?? []
        #expect(homelab.map(\.id) == ["homelab/2026-10-24-home-network.md", "homelab/2026-10-21-nas-setup.md"])
        #expect(homelab.map(\.date) == ["24 Oct", "21 Oct"])
        let work = tree.pinned[1].children ?? []
        #expect(work.map(\.id) == ["work/old", "work/2025-03-02-q1.md"], "folders before notes")
        #expect(work.last?.date == "Mar 2025")
        let daily = tree.rest[1].children ?? []
        #expect(daily.map(\.id) == ["daily/2026", "daily/2025"], "years newest first")
        #expect(daily[0].children?.first?.date == "", "journals show no date: the title is one")
    }

    @Test func agentDaysNewestFirstDigestOnTop() throws {
        let json = """
            {"root": "/r", "state": "/s", "day": "2026-10-28", "pins": [],
             "folders": {"daily": "daily", "agents": "agents", "weekly": "weekly"},
             "dirs": ["agents", "agents/2025", "agents/2026", "agents/2026/2026-10-27", "agents/2026/2026-10-28", "projects", "projects/2026", "projects/web"],
             "notes": [
               {"path": "agents/2026/2026-10-28/README.md", "title": "Agents"},
               {"path": "agents/2026/2026-10-28/work--copilot-cli--vuln--43fbe292.md", "title": "vuln", "created": "2026-10-28T10:39:00+01:00"},
               {"path": "agents/2026/2026-10-28/jaromac--claude-code--flok--f0ceca08.md", "title": "flok", "created": "2026-10-28T08:15:00+01:00"},
               {"path": "agents/2026/2026-10-28/jaromac--claude-code--notetaking--27810133.md", "title": "noteTaking", "created": "2026-10-28T11:56:39+01:00"}
             ],
             "back": {}}
            """
        let tree = SidebarTree.build(try JSONDecoder().decode(RepoIndex.self, from: Data(json.utf8)), thisYear: "2026")
        let agents = try #require(tree.rest.first { $0.id == "agents" })
        #expect(agents.children?.map(\.id) == ["agents/2026", "agents/2025"])
        #expect(agents.children?.first?.children?.map(\.id) == ["agents/2026/2026-10-28", "agents/2026/2026-10-27"])
        let day = agents.children?.first?.children?.first?.children?.map(\.name)
        #expect(day == ["Agents", "noteTaking", "vuln", "flok"], "the digest, then the latest session first")
        let projects = try #require(tree.rest.first { $0.id == "projects" })
        #expect(projects.children?.map(\.id) == ["projects/web", "projects/2026"], "named folders before dated ones")
    }

    @Test func dates() {
        #expect(SidebarTree.dated("2026-10-21-nas.md"))
        #expect(SidebarTree.dated("2026"))
        #expect(!SidebarTree.dated("notes.md"))
        #expect(!SidebarTree.dated("2026-1-21.md"))
        #expect(SidebarTree.shortDate("x/2026-01-05-a.md", thisYear: "2026") == "5 Jan")
        #expect(SidebarTree.shortDate("x/readme.md", thisYear: "2026") == "")
        #expect(SidebarTree.ancestors("a/b/c.md") == ["a", "a/b"])
        #expect(SidebarTree.ancestors("c.md") == [])
    }
}

@Suite struct SyncTests {
    @Test func statusJSONDecodes() throws {
        let a = SyncStatus.decode(Data(#"{"repo":"/r","state":"unpushed","ahead":2,"committed":0,"merged":false,"at":"2026-10-27T09:12:00.123456+01:00"}"#.utf8))
        #expect(a?.state == "unpushed" && a?.ahead == 2)
        let b = SyncStatus.decode(Data(#"{"state":"synced","at":"2026-10-27T09:12:00Z"}"#.utf8))
        #expect(b?.state == "synced")
        #expect(SyncStatus.decode(Data("{}".utf8)) == nil)
    }

    @Test func badgesAreGlyphAndWord() {
        let now = Date(timeIntervalSince1970: 1_800_000_000)
        func st(_ s: String, ahead: Int = 0, conflicts: [String]? = nil, age: TimeInterval = 60) -> SyncStatus {
            SyncStatus(state: s, ahead: ahead, conflicts: conflicts, message: nil, at: now.addingTimeInterval(-age))
        }
        #expect(Badge.of(nil, syncing: false, now: now).word == "not synced yet")
        #expect(Badge.of(st("synced"), syncing: true, now: now).word == "syncing")
        #expect(Badge.of(st("synced"), syncing: false, now: now) == Badge(glyph: "●", word: "synced", tone: .ok))
        #expect(Badge.of(st("unpushed", ahead: 3), syncing: false, now: now).glyph == "↑3")
        #expect(Badge.of(st("offline"), syncing: false, now: now).tone == .warn)
        #expect(Badge.of(st("conflict", conflicts: ["a", "b"]), syncing: false, now: now).word == "2 conflicts")
        #expect(Badge.of(st("error"), syncing: false, now: now).word == "sync error")
        #expect(Badge.of(st("synced", age: 3 * 3600), syncing: false, now: now).detail == "3h ago")
    }

    @Test func badgesSayWhyAndSinceWhen() throws {
        let now = Date(timeIntervalSince1970: 1_800_000_000)
        func badge(_ s: String, _ message: String? = nil, days: Double? = nil) -> Badge {
            Badge.of(SyncStatus(state: s, message: message, at: now, lastSynced: days.map { now.addingTimeInterval(-$0 * 86400) }), syncing: false, now: now)
        }
        let waiting = badge("waiting", "waiting for the editor to close before merging")
        #expect(waiting.word == "waiting" && waiting.tone == .muted && waiting.reason.isEmpty, "calm: nothing to do")
        let auth = badge("auth", "the remote does not let this machine in: no")
        #expect(auth.word == "key refused" && auth.glyph == "◆" && auth.tone == .alert)
        #expect(auth.reason == "the remote does not let this machine in: no")
        #expect(badge("offline", "offline: no route to host", days: 0.5).reason == "no route to host", "the word is said once")
        #expect(badge("offline", "offline: no route to host", days: 3).reason == "last synced 3d ago · no route to host")
        #expect(badge("unpushed", days: 3).reason == "last synced 3d ago")
        #expect(badge("synced", days: 3).reason.isEmpty)
        let st = SyncStatus.decode(Data(#"{"state":"waiting","at":"2026-10-27T09:12:00Z","last_synced":"2026-10-20T09:12:00.5Z"}"#.utf8))
        #expect(st?.lastSynced == ISO8601DateFormatter().date(from: "2026-10-20T09:12:00Z"))
    }

    @Test @MainActor func aRefusedKeyNeedsThePerson() {
        let ws = Workspace(nt: nil)
        for (state, needs) in [("auth", true), ("error", true), ("conflict", true), ("waiting", false), ("offline", false)] {
            ws.status = SyncStatus(state: state, at: .now)
            #expect(ws.needsYou == needs, "\(state)")
        }
    }

    @Test @MainActor func whatWentWrongStaysUntilItIsPutRight() async {
        let ws = Workspace(nt: nil)
        ws.fail("NAS is not saved", about: .save)
        ws.say("Deleted Disks")
        #expect(ws.trouble?.text == "NAS is not saved" && ws.flash == "Deleted Disks")
        ws.settled(.sync)
        #expect(ws.trouble != nil)
        ws.settled(.save)
        #expect(ws.trouble == nil)
    }
}

@Suite struct FuzzyTests {
    @Test func matchesInOrderAndScoresWordStarts() {
        #expect(Fuzzy.match("net", "Home network")?.at == [5, 6, 7])
        #expect(Fuzzy.match("xyz", "Home network") == nil)
        let start = Fuzzy.match("nas", "NAS setup")!.score
        let middle = Fuzzy.match("nas", "Financial reasons")!.score
        #expect(start > middle)
    }

    @Test func findRanksTitlesAndKeepsNewerOnTies() throws {
        let ix = try index()
        let hits = Fuzzy.find("net", in: ix.notes, limit: 5)
        #expect(hits.first?.note.title == "Home network")
        #expect(Fuzzy.find("q1", in: ix.notes, limit: 5).map(\.note.path) == ["work/2025-03-02-q1.md"])
    }
}

@Suite struct LinkTests {
    @Test func aClickOpensPicturesAndTextAndNoPrograms() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: "nt-links-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }
        for (name, opens) in [("a.png", true), ("a.HEIC", true), ("a.pdf", true), ("a.mp3", true), ("a.mov", true), ("a.txt", true),
                              ("a.command", false), ("a.sh", false), ("a.app", false), ("a.terminal", false), ("a.webloc", false),
                              ("a.html", false), ("a.svg", false), ("a.pkg", false), ("a", false)] {
            let u = dir.appending(path: name)
            try Data().write(to: u)
            #expect(Links.opens(u) == opens, "\(name)")
        }
        // a link is what it points at, and a folder is no picture
        try FileManager.default.createSymbolicLink(at: dir.appending(path: "b.png"), withDestinationURL: dir.appending(path: "a.command"))
        #expect(!Links.opens(dir.appending(path: "b.png")))
        try FileManager.default.createDirectory(at: dir.appending(path: "c.png"), withIntermediateDirectories: true)
        #expect(!Links.opens(dir.appending(path: "c.png")))
    }

    @Test func resolvesAgainstTheNote() {
        #expect(Links.resolve(from: "daily/2026/2026-10-27.md", "../../homelab/a%20b.md#setup") == "homelab/a b.md")
        #expect(Links.resolve(from: "n.md", "<my note.md>") == "my note.md")
        #expect(Links.resolve(from: "n.md", "../outside.md") == nil)
        #expect(Links.resolve(from: "n.md", "https://example.com") == nil)
        #expect(Links.resolve(from: "n.md", "/etc/hosts") == nil)
        #expect(Links.resolve(from: "/Users/me/docs/x.md", "img/a.png") == "/Users/me/docs/img/a.png", "a file outside the repository keeps its full path")
    }

    @Test func targets() {
        let exists: (String) -> Bool = { ["homelab/nas.md", "homelab/assets/a.pdf"].contains($0) }
        #expect(Links.target(from: "homelab/x.md", "nas.md#mounting", exists: exists) == .note("homelab/nas.md", anchor: "mounting"))
        #expect(Links.target(from: "homelab/x.md", "assets/a.pdf", exists: exists) == .file("homelab/assets/a.pdf"))
        #expect(Links.target(from: "homelab/x.md", "gone.md", exists: exists) == .missing("homelab/gone.md"))
        #expect(Links.target(from: "homelab/x.md", "#setup", exists: exists) == .anchor("setup"))
        #expect(Links.target(from: "homelab/x.md", "https://w4j.nl", exists: exists) == .web(URL(string: "https://w4j.nl")!))
        #expect(Links.target(from: "homelab/x.md", "javascript:alert(1)", exists: exists) == .invalid)
    }
}

@Suite struct PlumbingTests {
    @Test func ntErrorsLoseTheirPrefix() {
        #expect(NTError.message("nt: no notes repo at ~/notes: run nt init ~/notes\n") == "no notes repo at ~/notes: run nt init ~/notes")
        #expect(NTError.message("") == "nt failed without saying why")
    }

    @Test func pathHasGitAndRg() {
        let env = NT.environment(["PATH": "/usr/bin:/bin"], home: URL(filePath: "/Users/me"))
        let path = env["PATH"]!.split(separator: ":").map(String.init)
        #expect(path.prefix(2) == ["/usr/bin", "/bin"])
        #expect(path.contains("/opt/homebrew/bin") && path.contains("/Users/me/.local/bin"))
        #expect(env["NO_COLOR"] == "1")
    }

    @Test func assetsStayInTheRepository() {
        let root = URL(filePath: NSTemporaryDirectory()).appending(path: "nt-assets-test")
        #expect(AssetHandler.file(for: URL(string: "nt-asset://repo/homelab/assets/a%20b.png")!, root: root, outside: nil)?.lastPathComponent == "a b.png")
        #expect(AssetHandler.file(for: URL(string: "nt-asset://repo/../../etc/hosts")!, root: root, outside: nil) == nil)
        #expect(AssetHandler.file(for: URL(string: "nt-asset://repo/homelab/%2E%2E/%2E%2E/etc/hosts")!, root: root, outside: nil) == nil)
        // a file from outside the repository: its folder, nothing above it
        let doc = URL(filePath: "/Users/me/docs/x.md")
        #expect(AssetHandler.file(for: URL(string: "nt-asset://repo//Users/me/docs/img/a.png")!, root: root, outside: doc)?.path == "/Users/me/docs/img/a.png")
        #expect(AssetHandler.file(for: URL(string: "nt-asset://repo//Users/me/docs/../secret.png")!, root: root, outside: doc) == nil)
        #expect(AssetHandler.file(for: URL(string: "nt-asset://repo//Users/me/docs/img/a.png")!, root: root, outside: nil) == nil)
    }

    @Test func aFileOutsideTheRepositoryIsItsOwnPath() {
        let root = URL(filePath: "/r")
        #expect(Workspace.fileURL("work/a.md", root: root)?.path == "/r/work/a.md")
        #expect(Workspace.fileURL("/Users/me/docs/x.md", root: root)?.path == "/Users/me/docs/x.md")
        #expect(Workspace.fileURL("work/a.md", root: nil) == nil)
        #expect(Workspace.heading("---\ntitle: x\n---\n\n# The title \n\ntext") == "The title")
        #expect(Workspace.heading("text\n## not it\n") == nil)
        #expect(Workspace.heading("# First\n# Second\n") == "First")
    }

    @Test func aFileFromFinderIsItsNoteOnlyInsideTheRepository() throws {
        let fm = FileManager.default
        let base = URL(filePath: "/tmp").appending(path: "nt-finder-\(UUID().uuidString)") // /tmp is a link to /private/tmp
        let root = base.appending(path: "notes")
        try fm.createDirectory(at: root.appending(path: "work"), withIntermediateDirectories: true)
        try fm.createDirectory(at: base.appending(path: "notes-2"), withIntermediateDirectories: true)
        defer { try? fm.removeItem(at: base) }
        for p in ["notes/work/a.md", "notes/README.md", "notes-2/a.md"] {
            try "x".write(to: base.appending(path: p), atomically: true, encoding: .utf8)
        }
        let priv = URL(filePath: "/private" + root.path)
        #expect(Workspace.relative(priv.appending(path: "work/a.md"), in: root) == "work/a.md")
        #expect(Workspace.relative(root.appending(path: "work/../README.md"), in: priv) == "README.md")
        #expect(Workspace.relative(base.appending(path: "notes-2/a.md"), in: root) == nil, "a sibling with the same prefix is outside")
        #expect(Workspace.relative(root, in: root) == nil)
    }

    @Test func watcherIgnoresGitAndTempFiles() {
        #expect(RepoWatcher.relevant("/n/homelab/a.md", root: "/n"))
        #expect(!RepoWatcher.relevant("/n/.git/index", root: "/n"))
        #expect(!RepoWatcher.relevant("/n/homelab/.nt-tmp-123", root: "/n"))
        #expect(!RepoWatcher.relevant("/elsewhere/a.md", root: "/n"))
    }
}

@Suite struct HistoryTests {
    typealias Visit = Workspace.Visit

    @Test func backKeepsTheLastFifty() {
        var h: [Visit] = []
        for i in 0..<60 { h = Workspace.push(Visit(path: "n\(i).md", top: Double(i)), on: h) }
        #expect(h.count == Workspace.historyMax)
        #expect(h.first == Visit(path: "n10.md", top: 10))
        #expect(h.last == Visit(path: "n59.md", top: 59))
    }

    @Test func aMovedNoteKeepsItsPlaceInTheHistory() {
        let h = [Visit(path: "work/a.md", top: 120), Visit(path: "work/b.md", top: 0), Visit(path: "home/c.md", top: 40)]
        let moved = h.map { $0.moved("work", "jobs") }
        #expect(moved.map(\.path) == ["jobs/a.md", "jobs/b.md", "home/c.md"])
        #expect(moved[0].top == 120)
        #expect(Visit(path: "work/a.md", top: 1).moved("work/a.md", "work/d.md").path == "work/d.md")
        #expect(Visit(path: "workshop/a.md", top: 1).moved("work", "jobs").path == "workshop/a.md")
    }

    @Test func aDeletedNoteLeavesTheHistory() {
        var h = [Visit(path: "work/a.md", top: 0), Visit(path: "work/b.md", top: 0), Visit(path: "workshop/c.md", top: 0)]
        h.removeAll { $0.names("work") }
        #expect(h.map(\.path) == ["workshop/c.md"])
        h.removeAll { $0.names("workshop/c.md") }
        #expect(h.isEmpty)
    }
}

@Suite struct DesignSystemTests {
    struct Tokens: Decodable {
        struct Color: Decodable {
            struct Token: Decodable {
                let name: String
                let value: [String: String]
            }
            let tokens: [Token]
        }
        let color: Color
    }

    private func hex(_ v: UInt32) -> String { String(format: "#%06X", v) }

    @Test func brandMatchesTokensJSON() throws {
        let data = try Data(contentsOf: repo.appending(path: "docs/design-system/tokens.json"))
        let tokens = try JSONDecoder().decode(Tokens.self, from: data).color.tokens
        for (name, value) in Brand.tokens {
            let t = try #require(tokens.first { $0.name == name }, "\(name) is not in tokens.json")
            #expect(hex(value.light) == t.value["light"]?.uppercased(), "\(name) light")
            #expect(hex(value.dark) == t.value["dark"]?.uppercased(), "\(name) dark")
        }
    }

    @Test func accentColorAssetIsTheAccentToken() throws {
        let url = repo.appending(path: "app/macos/Nt/Assets.xcassets/AccentColor.colorset/Contents.json")
        let json = try String(contentsOf: url, encoding: .utf8).replacingOccurrences(of: " ", with: "")
        let accent = try #require(Brand.tokens["accent"])
        for v in [accent.light, accent.dark] {
            let r = String(format: "\"red\":\"0x%02X\"", v >> 16 & 0xFF)
            let g = String(format: "\"green\":\"0x%02X\"", v >> 8 & 0xFF)
            let b = String(format: "\"blue\":\"0x%02X\"", v & 0xFF)
            #expect(json.contains(r) && json.contains(g) && json.contains(b), "accent \(hex(v))")
        }
    }
}
