import SwiftUI

/// FindBar finds in the note on screen: the words typed are marked as a search's are and the
/// note goes to the first hit from the cursor; Return the next, ⇧Return the one before, Escape
/// closes the bar and takes the marks off. Above the note: on the Mac from Edit › Find in Note
/// (⌘F), on the phone from the note's menu.
struct FindBar: View {
    @Environment(Workspace.self) private var ws
    @FocusState private var focused: Bool

    #if os(macOS)
    private let gap: CGFloat = 8
    #else
    private let gap: CGFloat = 20 // between buttons a finger presses
    #endif

    var body: some View {
        @Bindable var ws = ws
        HStack(spacing: gap) {
            Image(systemName: "magnifyingglass")
                .font(Brand.text(12))
                .foregroundStyle(Brand.muted)
            TextField("Find in note", text: $ws.findText)
                .textFieldStyle(.plain)
                .focused($focused)
                .onSubmit { ws.findStep(1) }
                .onChange(of: ws.findText) { ws.findInNote(ws.findText) }
                .accessibilityLabel("Find in note")
            Text(ws.findCount)
                .font(Brand.mono(11))
                .foregroundStyle(Brand.muted)
            Button { ws.findStep(-1) } label: { Image(systemName: "chevron.up").touchTarget(14) }
                .accessibilityLabel("The hit before")
            Button { ws.findStep(1) } label: { Image(systemName: "chevron.down").touchTarget(14) }
                .accessibilityLabel("The next hit")
            Button { ws.closeFind() } label: { Image(systemName: "xmark").touchTarget(14) }
                .accessibilityLabel("Done")
        }
        .buttonStyle(.plain)
        .font(Brand.text(13))
        .foregroundStyle(Brand.ink)
        .padding(.horizontal, 10)
        #if os(macOS)
        .frame(height: 28)
        #else
        .frame(minHeight: 44)
        #endif
        .background(Brand.sunk, in: RoundedRectangle(cornerRadius: 8))
        .overlay(RoundedRectangle(cornerRadius: 8).stroke(Brand.line))
        .padding(.horizontal, 18)
        .padding(.top, 8)
        .onAppear { focused = true }
        .onChange(of: ws.findFocus) { focused = true }
        .onKeyPress(.escape) {
            ws.closeFind()
            return .handled
        }
        .onKeyPress(keys: [.return]) { press in
            guard press.modifiers.contains(.shift) else { return .ignored }
            ws.findStep(-1)
            return .handled
        }
    }
}
