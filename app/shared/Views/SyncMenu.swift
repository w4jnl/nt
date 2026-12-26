// SyncMenu is what the sync badge opens when sync needs the person (docs/design.md §8): each note
// that changed on two devices, with its conflict copy to open and delete; else the whole message
// of what stopped sync. Sync Now is at its end.
import SwiftUI

struct SyncMenu: View {
    @Environment(Workspace.self) private var ws

    var body: some View {
        let copies = ws.conflictCopies
        if !copies.isEmpty {
            Section("Changed on two devices") {
                ForEach(copies) { c in
                    Menu {
                        Button("Open the \(c.isNote ? "Note" : "Image")") { ws.openVersion(c.original) }
                            .disabled(!ws.exists(c.original))
                        Button { ws.openVersion(c.path) } label: {
                            Text("Open the Copy")
                            Text(c.when(.now))
                        }
                        Divider()
                        Button("Delete the Copy…", role: .destructive) { ws.ask = .delete(c.path) }
                    } label: {
                        Text(ws.title(c.original))
                        Text("copy from \(c.host)")
                    }
                }
            }
        } else {
            let message = ws.status?.message ?? ""
            if !message.isEmpty {
                Section("Sync stopped") {
                    // a menu does not wrap a line
                    ForEach(Array(Self.lines(message, 56).enumerated()), id: \.offset) { Text($0.element) }
                }
                Button("Copy the Message") { ws.copy(message) }
            }
        }
        Divider()
        Button("Sync Now") { Task { await ws.syncNow() } }
        #if os(macOS)
            .keyboardShortcut("s", modifiers: [.command, .option])
        #endif
    }

    /// lines breaks text between words into lines of at most max characters; a longer word has a
    /// line of its own.
    nonisolated static func lines(_ text: String, _ max: Int) -> [String] {
        var out: [String] = []
        for word in text.split(whereSeparator: \.isWhitespace) {
            if let last = out.last, last.count + 1 + word.count <= max {
                out[out.count - 1] = last + " " + word
            } else {
                out.append(String(word))
            }
        }
        return out
    }
}
