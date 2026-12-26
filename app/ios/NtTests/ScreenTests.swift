// The phone's screens and what the app says on them: the text sizes that follow the system's, how
// far a note was scrolled when Back returns to it, a talk whose lines could not be added, and a
// host whose key changed. The ones that run nt are in LibGitTests' suite, which runs one at a
// time: nt in this process takes its paths from the environment.
import AVFoundation
import Foundation
import SwiftUI
import Testing
import UIKit
@testable import Nt

@MainActor
struct ScreenTests {
    @Test func theNoteFollowsTheSystemsTextSize() {
        #expect(TextSize.system(.large) == 1)
        #expect(TextSize.system(.small) < 1)
        #expect(TextSize.system(.extraExtraLarge) > 1.2)
        #expect(TextSize.system(.accessibilityExtraExtraExtraLarge) == 2, "no larger: a line keeps some words")
    }

    @Test func aSizeIsTheTextStyleNearestToIt() {
        for (size, style) in [(11.0, Font.TextStyle.caption2), (12, .caption), (13, .footnote), (15, .subheadline), (17, .body), (28, .title)] {
            #expect(Brand.style(size) == style, "\(size)")
        }
    }

    @Test func anInterruptionIsSaid() {
        func notice(_ t: AVAudioSession.InterruptionType) -> Notification {
            Notification(name: AVAudioSession.interruptionNotification, userInfo: [AVAudioSessionInterruptionTypeKey: t.rawValue])
        }
        #expect(Listener.interruption(notice(.began))?.contains("Listening stopped") == true)
        #expect(Listener.interruption(notice(.ended)) == nil)
    }

    @Test func aChangedHostKeyIsTrustedOnlyWhenAsked() throws {
        let dir = FileManager.default.temporaryDirectory.appending(path: "nt-hosts-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: dir) }
        let known = dir.appending(path: "known_hosts.json")
        let r = Remote(key: nil, comment: "nt@test", knownHosts: known)
        #expect(r.trust(host: "nas", fingerprint: "one") == nil, "trusted the first time")
        #expect(r.trust(host: "git", fingerprint: "g") == nil && Remote.changed(known) == nil)

        let why = try #require(r.trust(host: "nas", fingerprint: "two"))
        #expect(why.contains("Settings"), "it says where to trust it")
        let c = try #require(Remote.changed(known))
        #expect(c == Remote.Changed(host: "nas", was: "one", now: "two"))
        #expect(r.trust(host: "nas", fingerprint: "two") != nil, "asking changes nothing")

        try Remote.trustNew(c, in: known)
        #expect(r.trust(host: "nas", fingerprint: "two") == nil && Remote.changed(known) == nil)
        #expect(r.trust(host: "nas", fingerprint: "three") != nil, "only the key shown is trusted")
        #expect(r.trust(host: "git", fingerprint: "g") == nil)
        // the old key again: nothing to ask any more
        #expect(r.trust(host: "nas", fingerprint: "two") == nil && Remote.changed(known) == nil)
    }
}

extension LibGitTests {
    @MainActor private func phone() async throws -> (Workspace, URL) {
        let place = Place(base: base.appending(path: "phone"))
        try place.configure(host: "iphone")
        try LibGit.create(at: place.notes, bare: false)
        let ws = Workspace(nt: NT(core: try Core(place: place, git: LibGit(root: place.notes, author: "iphone", remote: plain))))
        return (ws, place.notes)
    }

    @MainActor private func until(_ what: String, _ ok: () async -> Bool) async throws {
        let end = ContinuousClock.now + .seconds(15)
        while ContinuousClock.now < end {
            if await ok() { return }
            try await Task.sleep(for: .milliseconds(50))
        }
        Issue.record("timed out waiting for \(what)")
        throw CancellationError()
    }

    @Test @MainActor func backShowsEachScreenScrolledAsItWas() async throws {
        let (ws, notes) = try await phone()
        let long = "# Long\n\n" + (1...200).map { "Line \($0)\n\n" }.joined()
        try write(notes, "tech/a.md", long)
        try write(notes, "tech/b.md", long)
        #expect(await ws.prepare())
        let editor = try #require(ws.editor)
        // on screen, or the page is given no frames to draw
        let windows = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.flatMap(\.windows)
        let window = try #require(windows.first)
        editor.web.frame = window.bounds
        window.addSubview(editor.web)
        defer { editor.web.removeFromSuperview() }
        try await until("the page") { editor.ready }
        let (first, second, third) = (UUID(), UUID(), UUID())
        await ws.open("tech/a.md", from: first)
        ws.scrollForTest(900)
        try await until("the scroll") { await editor.top() > 800 }
        let top = await editor.top()

        await ws.open("tech/b.md", from: second) // a link followed: a screen of its own
        #expect(await editor.top() < 10)
        await ws.open("tech/a.md", from: third) // and one back to the first note, on a third
        #expect(await editor.top() < 10)
        await ws.open("tech/b.md", from: second)
        await ws.open("tech/a.md", from: first)
        try await until("the first screen as it was") { abs(await editor.top() - top) < 40 }
        await ws.settle()
    }

    @Test @MainActor func aTalkStaysOpenUntilEveryLineIsIn() async throws {
        let (ws, notes) = try await phone()
        #expect(await ws.prepare())
        // the journals' folder is a file: no line can be added
        try write(notes, "daily", "in the way\n")
        let talk = Talk(workspace: ws)
        talk.listener.words?("Called the ISP")
        #expect(await talk.finish() == false)
        #expect(talk.shown.map(\.text) == ["Called the ISP"] && talk.shown[0].failed && talk.problem.contains("Not added"))

        try FileManager.default.removeItem(at: notes.appending(path: "daily"))
        #expect(await talk.finish())
        #expect(talk.added.count == 1 && !talk.added[0].failed && talk.problem.isEmpty)
        #expect(ws.log(of: ws.today).map(\.text) == ["Called the ISP"])
        await ws.settle()
    }
}

extension Workspace {
    func scrollForTest(_ y: Double) {
        editor?.web.evaluateJavaScript("document.querySelector('.cm-scroller').scrollTop = \(y)", completionHandler: nil)
    }
}
