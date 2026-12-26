// The sync badge's menu without a screen: a conflict copy's name, the lines of a long message, and,
// through the bundled nt on a scratch repository with a remote, a conflict that ends when its copy
// is deleted.
import Foundation
import Testing
@testable import Nt

struct ConflictCopyTests {
    @Test func theNameSaysWhatItIsACopyOf() throws {
        let c = try #require(ConflictCopy("lab/2026-12-20-nas.conflict-work-mbp-20261226T094100.md"))
        #expect(c.original == "lab/2026-12-20-nas.md" && c.host == "work-mbp" && c.isNote)
        let at = try #require(c.at)
        #expect(c.when(at.addingTimeInterval(3600)) == "today 09:41")
        #expect(c.when(at.addingTimeInterval(3 * 86400)).hasSuffix("dec 09:41") || c.when(at.addingTimeInterval(3 * 86400)).hasPrefix("26 dec"))
        let image = try #require(ConflictCopy("assets/rack.conflict-iphone-20261226T094100-2.png"))
        #expect(image.original == "assets/rack.png" && image.host == "iphone" && !image.isNote)
        #expect(ConflictCopy("nas.conflict-b-20261226T094100.md")?.original == "nas.md")
        for p in ["lab/nas.md", "lab/on.conflict-handling.md", "x.conflict-b-20261226T094100.d/nas.md"] {
            #expect(ConflictCopy(p) == nil)
        }
    }

    @Test func aLongMessageIsBrokenIntoLines() {
        #expect(SyncMenu.lines("the remote refused the key", 12) == ["the remote", "refused the", "key"])
        #expect(SyncMenu.lines("see averylongwordindeed now", 8) == ["see", "averylongwordindeed", "now"])
        #expect(SyncMenu.lines("one\ntwo", 20) == ["one two"])
    }
}

@MainActor
struct ConflictActionTests {
    @Test func deletingTheCopyEndsTheConflict() async throws {
        let base = FileManager.default.temporaryDirectory.appending(path: "nt-conflict-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: base) }
        let root = base.appending(path: "notes")
        try FileManager.default.createDirectory(at: root.appending(path: "lab"), withIntermediateDirectories: true)
        let copy = "lab/nas.conflict-iphone-20261226T094100.md"
        try "# NAS setup\n\nthis one stays\n".write(to: root.appending(path: "lab/nas.md"), atomically: true, encoding: .utf8)
        try "# NAS setup\n\nfrom the phone\n".write(to: root.appending(path: copy), atomically: true, encoding: .utf8)
        let config = base.appending(path: "config.toml")
        try "repo = \"\(root.path)\"\nhost = \"mbp\"\n[sync]\nauto = false\n".write(to: config, atomically: true, encoding: .utf8)
        let bundled = try #require(NT.locate(), "the app bundles nt")
        var env = bundled.environment
        env["NT_CONFIG"] = config.path
        env["NT_STATE"] = base.appending(path: "state").path
        env["NT_REPO"] = root.path
        for who in ["AUTHOR", "COMMITTER"] {
            env["GIT_\(who)_NAME"] = "nt-test"
            env["GIT_\(who)_EMAIL"] = "test@example.com"
        }
        let remote = base.appending(path: "remote.git").path
        for args in [["init", "-q", "--bare", "-b", "main", remote], ["init", "-q", "-b", "main", root.path], ["-C", root.path, "remote", "add", "origin", remote]] {
            let git = Process()
            git.executableURL = URL(filePath: "/usr/bin/git")
            git.arguments = args
            try git.run()
            git.waitUntilExit()
            #expect(git.terminationStatus == 0)
        }
        let ws = Workspace(nt: NT(executable: bundled.executable, environment: env))
        #expect(await ws.prepare())
        await ws.syncNow()
        #expect(ws.needsYou && ws.conflictCopies.map(\.path) == [copy])
        let c = try #require(ws.conflictCopies.first)
        #expect(ws.exists(c.original) && ws.title(c.original) == "NAS setup")
        #expect(ws.title(copy) == "Copy from iphone: NAS setup")

        #expect(await ws.remove(copy))
        #expect(!ws.exists(copy) && ws.exists("lab/nas.md"))
        #expect(ws.conflictCopies.isEmpty && ws.status?.state == "synced" && ws.trouble == nil)
    }
}
