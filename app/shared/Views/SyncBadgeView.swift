import SwiftUI

/// SyncBadgeView is the sync state as glyph and word, with why under it when sync needs looking
/// at; a click syncs now, or opens SyncMenu when sync needs the person.
struct SyncBadgeView: View {
    @Environment(Workspace.self) private var ws
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var hover = false
    #if os(macOS)
    private static let height: CGFloat = 24
    private let glyph = Font.system(size: 10)
    #else
    private static let height: CGFloat = 44 // for a finger
    private let glyph = Brand.text(13)
    #endif
    private static let spinner = ["◐", "◓", "◑", "◒"]

    var body: some View {
        if ws.needsYou, !ws.syncing {
            // outside the timeline, whose updates could close an open menu
            let b = Badge.of(ws.status, syncing: false, now: .now)
            Menu { SyncMenu() } label: { label(b, spin: nil) }
                .menuStyle(.button)
                .menuIndicator(.hidden)
                .menuOrder(.fixed) // it opens upwards, where iOS would turn it over
                .buttonStyle(.plain)
                .fixedSize(horizontal: false, vertical: true)
                .onHover { hover = $0 }
                .help(b.detail)
                .accessibilityLabel("Sync state: \(b.word)\(b.reason.isEmpty ? "" : ", " + b.reason). What to do")
        } else {
            TimelineView(.periodic(from: Badge.launched, by: ws.syncing ? 0.15 : 30)) { ctx in
                let b = Badge.of(ws.status, syncing: ws.syncing, now: ctx.date)
                let frame = Int(ctx.date.timeIntervalSinceReferenceDate / 0.15) % Self.spinner.count
                Button {
                    Task { await ws.syncNow() }
                } label: {
                    label(b, spin: ws.syncing && !reduceMotion ? Self.spinner[frame] : nil)
                }
                .buttonStyle(.plain)
                .onHover { hover = $0 }
                .help(b.detail.isEmpty ? "Sync now  ⌥⌘S" : b.detail + ". Click to sync now  ⌥⌘S")
                .accessibilityLabel("Sync state: \(b.word)\(b.reason.isEmpty ? "" : ", " + b.reason). Sync now")
            }
        }
    }

    private func label(_ b: Badge, spin: String?) -> some View {
        let looks = b.tone == .warn || b.tone == .alert
        return VStack(alignment: .leading, spacing: 1) {
            HStack(spacing: 6) {
                (spin.map { Text($0) } ?? b.mark)
                    .font(looks ? Brand.text(13, .bold) : glyph)
                    .foregroundStyle(Brand.tone(b.tone))
                Text(b.word)
                    .font(Brand.text(12, looks ? .semibold : .regular))
                    .foregroundStyle(looks ? Brand.tone(b.tone) : Brand.muted)
            }
            if !b.reason.isEmpty {
                Text(b.reason)
                    .font(Brand.text(11))
                    .foregroundStyle(Brand.muted)
                    .lineLimit(1)
            }
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 2)
        .frame(minHeight: Self.height)
        .background(hover ? Brand.sunk : .clear, in: RoundedRectangle(cornerRadius: 6))
        .contentShape(Rectangle())
    }
}

extension Badge {
    /// mark is the glyph as it is drawn: the dashed ring of offline as a symbol, since the
    /// system's face draws ◌ too faintly to see.
    var mark: Text { glyph == "◌" ? Text(Image(systemName: "circle.dashed")) : Text(glyph) }
}

extension Brand {
    static func tone(_ t: Badge.Tone) -> Color {
        switch t {
        case .ok: ok
        case .accent: accent
        case .muted: muted
        case .warn: warn
        case .alert: alert
        case .faint: faint
        }
    }
}
