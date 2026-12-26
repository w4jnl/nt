// What the app has to say, over whatever the window or the screen shows: a line for a moment
// (Workspace.say), and what went wrong (Workspace.fail), which stays until it is dismissed or put
// right. GoneBar is the note whose file another writer renamed or deleted.
import SwiftUI

struct FlashView: View {
    @Environment(Workspace.self) private var ws

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if !ws.flash.isEmpty {
                line { Text(ws.flash) }
            }
            if let t = ws.trouble {
                line {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text("\(Text("◆").foregroundStyle(Brand.alert)) \(t.text)")
                            .textSelection(.enabled)
                        Button { ws.trouble = nil } label: {
                            Image(systemName: "xmark")
                                .foregroundStyle(Brand.muted)
                                .touchTarget(16)
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel("Dismiss")
                    }
                }
                .accessibilityElement(children: .contain)
            }
        }
        .animation(.easeOut(duration: 0.2), value: ws.flash)
        .animation(.easeOut(duration: 0.2), value: ws.trouble)
    }

    private func line(@ViewBuilder _ words: () -> some View) -> some View {
        words()
            .font(Brand.text(12))
            .foregroundStyle(Brand.ink)
            .padding(.horizontal, 12)
            .padding(.vertical, 6)
            .background(Brand.surface, in: RoundedRectangle(cornerRadius: 14))
            .overlay(RoundedRectangle(cornerRadius: 14).stroke(Brand.line))
            .transition(.opacity)
    }
}

/// GoneBar is above a note whose file was renamed or deleted elsewhere while it was on screen:
/// the note takes no writing, and is kept as a new note or closed.
struct GoneBar: View {
    @Environment(Workspace.self) private var ws

    var body: some View {
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 14) {
                words
                Spacer(minLength: 0)
                buttons
            }
            VStack(alignment: .leading, spacing: 8) {
                words
                buttons
            }
        }
        .font(Brand.text(13))
        .foregroundStyle(Brand.ink)
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Brand.sunk, in: RoundedRectangle(cornerRadius: 8))
        .overlay(RoundedRectangle(cornerRadius: 8).stroke(Brand.line))
        .padding(.horizontal, 18)
        .padding(.top, 8)
    }

    private var words: some View {
        Text("\(Text("◆").foregroundStyle(Brand.alert)) This note was renamed or deleted elsewhere.\(ws.unsaved ? " What you typed last is not saved." : "")")
            .fixedSize(horizontal: false, vertical: true)
    }

    private var buttons: some View {
        HStack(spacing: 14) {
            Button("Keep as a new note") { Task { await ws.keepGone() } }
            Button("Close") { Task { await ws.closeGone() } }
        }
        .fixedSize()
        #if os(iOS)
        .frame(minHeight: 44)
        #endif
        .foregroundStyle(Brand.accent)
        .buttonStyle(.plain)
    }
}

extension View {
    /// touchTarget lets a finger land n points outside what is drawn, on iPhone and iPad, where a
    /// target is 44 points; the layout keeps the drawn size.
    @ViewBuilder
    func touchTarget(_ n: CGFloat) -> some View {
        #if os(iOS)
        padding(n).contentShape(Rectangle()).padding(-n)
        #else
        contentShape(Rectangle())
        #endif
    }
}
