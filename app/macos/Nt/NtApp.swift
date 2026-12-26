// nt for Mac: the notes repository in two columns, the folders beside the note, the note in
// live preview. One window; the keys are the terminal browser's, with Command. nt's mark in the
// menu bar, and a shortcut that adds a line to today from anywhere; Settings for nt's and the
// app's own.
import SwiftUI

@main
struct NtApp: App {
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var app
    private var workspace: Workspace { app.workspace }

    var body: some Scene {
        Window("nt", id: "main") {
            ContentView()
                .environment(workspace)
                .task {
                    // For screenshots: -NTAppearance dark or light, else the system's.
                    switch UserDefaults.standard.string(forKey: "NTAppearance") {
                    case "dark": NSApp.appearance = NSAppearance(named: .darkAqua)
                    case "light": NSApp.appearance = NSAppearance(named: .aqua)
                    default: break
                    }
                    await workspace.start()
                    // For screenshots: -NTCapture today or todo opens the capture panel, with
                    // -NTQuery typed into it and, with -NTPlaces 1, its folder list open;
                    // -NTShot <dir> keeps it off screen, for screencapture (CapturePanel.shot).
                    if let mode = UserDefaults.standard.string(forKey: "NTCapture") {
                        let m: Capture.Mode = mode == "todo" ? .todo : .today
                        if let dir = UserDefaults.standard.string(forKey: "NTShot") {
                            app.capture.panel?.shot(m, to: dir)
                        } else {
                            app.capture.open(m)
                        }
                        app.capture.text = UserDefaults.standard.string(forKey: "NTQuery") ?? ""
                        if UserDefaults.standard.bool(forKey: "NTPlaces") { app.capture.openPlaces() }
                    }
                }
                .frame(minWidth: 720, minHeight: 480)
        }
        .defaultSize(width: 1180, height: 820)
        .commands {
            NtCommands(workspace: workspace, capture: app.capture)
        }

        MenuBarExtra {
            MenuBarMenu()
                .environment(workspace)
                .environment(app.capture)
                .environment(app.captureKey)
                .environment(app.clock)
        } label: {
            MenuBarLabel()
                .environment(workspace)
                .environment(app.clock)
        }

        Settings {
            SettingsView()
                .environment(workspace)
                .environment(app.captureKey)
        }
    }
}

/// NtCommands are the menu bar's: what the window and its right-clicks do, with their keys. One
/// that shows something in the window opens it first, since nt lives on without it.
struct NtCommands: Commands {
    let workspace: Workspace
    let capture: Capture
    @Environment(\.openWindow) private var openWindow

    var body: some Commands {
        CommandGroup(before: .sidebar) {
            Button("Back") { Task { await workspace.back() } }
                .keyboardShortcut("[")
                .disabled(!workspace.canGoBack)
            Divider()
            Button(workspace.sidebar ? "Hide Sidebar" : "Show Sidebar") { workspace.sidebar.toggle() }
                .keyboardShortcut("s", modifiers: [.command, .control])
            Toggle("Focus Mode", isOn: Binding(get: { workspace.focusMode }, set: { _ in workspace.toggleFocus() }))
                .keyboardShortcut("l", modifiers: [.command, .shift])
            Toggle("Reading Mode", isOn: Binding(get: { workspace.note?.readOnly == true || workspace.reading }, set: { _ in workspace.toggleReading() }))
                .keyboardShortcut("e")
                .disabled(workspace.note == nil || workspace.note?.readOnly == true)
            Picker("Text Size", selection: Binding(get: { workspace.textSize }, set: { workspace.textSize = $0 })) {
                ForEach(TextSize.allCases) { Text($0.name).tag($0) }
            }
        }
        CommandGroup(after: .textEditing) {
            // Todos has a search of its own; Calendar and Agents have nothing to find in
            Button("Find in Note…") { if workspace.selection == .todos { workspace.askSearch() } else { workspace.openFind() } }
                .keyboardShortcut("f")
                .disabled(!workspace.noteShown && workspace.selection != .todos)
            Button("Find Next") { workspace.findStep(1) }
                .keyboardShortcut("g")
                .disabled(!workspace.finding || !workspace.noteShown)
            Button("Find Previous") { workspace.findStep(-1) }
                .keyboardShortcut("g", modifiers: [.command, .shift])
                .disabled(!workspace.finding || !workspace.noteShown)
        }
        // one group: a group placed after .newItem is dropped once .newItem is replaced
        CommandGroup(replacing: .newItem) {
            Button("New Note…") { inWindow { workspace.palette = .new } }
                .keyboardShortcut("n")
                .disabled(workspace.phase != .ready)
            Button("New Todo…") { inWindow { workspace.ask = .newTodo(workspace.todoFolder) } }
                .keyboardShortcut("n", modifiers: [.command, .shift])
                .disabled(workspace.phase != .ready)
            Button("Add to Today…") { capture.open(.today) }
            Divider()
            Button("Today") { inWindow { Task { await workspace.openToday() } } }
                .keyboardShortcut("t")
            Button("Open…") { inWindow { workspace.palette = .open } }
                .keyboardShortcut("p")
            Button("Search…") { inWindow { workspace.askSearch() } }
                .keyboardShortcut("f", modifiers: [.command, .shift])
            Divider()
            let s = workspace.subject
            Button("Rename…") { if let s { inWindow { workspace.ask = .rename(s.path) } } }
                .disabled(s.map { workspace.fixed($0.path) } ?? true)
            Button("Move…") { if let s { inWindow { workspace.ask = .move(s.path) } } }
                .disabled(s.map { workspace.fixed($0.path) } ?? true)
            Button("Delete…") { if let s { inWindow { workspace.ask = .delete(s.path) } } }
                .disabled(s.map { !workspace.deletable($0.path) } ?? true)
            Divider()
            Button("Sync Now") { Task { await workspace.syncNow() } }
                .keyboardShortcut("s", modifiers: [.command, .option])
        }
    }

    /// inWindow does what shows in the window with the window open and in front.
    private func inWindow(_ act: () -> Void) {
        openWindow(id: "main")
        act()
    }
}

/// AppDelegate holds the workspace, the capture panel and its shortcut, and saves the note when
/// the person leaves the app or quits. Closing the window leaves nt in the menu bar.
@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    let workspace = Workspace()
    lazy var capture = Capture(workspace: workspace)
    private lazy var panel = CapturePanel(capture: capture)
    lazy var captureKey = CaptureKey { [weak self] in self?.capture.open(.today) }
    let clock = MenuClock()

    func applicationDidFinishLaunching(_ notification: Notification) {
        _ = panel
        captureKey.start()
        // Today is the new day's at midnight, or when the app next comes to the front: nt's day may
        // begin later (day_starts)
        NotificationCenter.default.addObserver(forName: .NSCalendarDayChanged, object: nil, queue: .main) { [weak self] _ in
            Task { @MainActor in await self?.workspace.dayTurned() }
        }
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }

    /// A markdown file from Finder, the Dock or `open -a nt` (Info.plist lists the type): the
    /// window comes forward and the note opens, when the file is in the repository
    /// (Workspace.openFile). Of several, the last.
    func application(_ application: NSApplication, open urls: [URL]) {
        NSApp.activate()
        if let w = NSApp.windows.first(where: { $0.identifier?.rawValue.hasPrefix("main") == true }) {
            w.makeKeyAndOrderFront(nil)
        } else {
            _ = NSApp.delegate?.applicationShouldHandleReopen?(NSApp, hasVisibleWindows: false)
        }
        guard let url = urls.last else { return }
        Task { await workspace.openFile(url) }
    }

    func applicationDidBecomeActive(_ notification: Notification) {
        workspace.active = true
        Task { await workspace.dayTurned() }
    }

    func applicationDidResignActive(_ notification: Notification) {
        workspace.active = false
        Task { await workspace.settle() }
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        guard workspace.editor != nil else { return .terminateNow }
        Task {
            let why = await workspace.finish()
            sender.reply(toApplicationShouldTerminate: why.map(quitAnyway) ?? true)
        }
        return .terminateLater
    }

    /// quitAnyway asks whether to quit with a note that is not saved. Return, and Escape, stay.
    private func quitAnyway(_ why: String) -> Bool {
        let a = NSAlert()
        a.alertStyle = .warning
        a.messageText = "Quit without saving?"
        a.informativeText = "\(why). What you typed since the last save goes when nt quits."
        a.addButton(withTitle: "Cancel")
        a.addButton(withTitle: "Quit Anyway").hasDestructiveAction = true
        NSApp.activate()
        return a.runModal() == .alertSecondButtonReturn
    }
}
