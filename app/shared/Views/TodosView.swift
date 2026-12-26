import SwiftUI

/// TodosView is every todo in the notes, as the terminal browser's todo list shows them: the open
/// ones that are due or in progress first, overdue ahead, with their dates in words and where
/// they are; the other open ones under a heading per list and section, as the file has them,
/// with a gap where it has a blank line; a field that adds one, and the done ones below. A todo
/// added goes to Inbox in todo.md, or, with a todo under a heading selected, to the end of its
/// paragraph; the field's menu names the place and has every list and section, and New Section…. "from every note" in the summary is a menu that keeps to one folder's todos, at
/// any depth, as `nt todo <folder>` does; a todo added then goes to that folder's todo.md. Search todos,
/// the view's own field, keeps to the todos with the words typed, in their text or their note's
/// name. A click on ○ checks a todo; arrows move, space checks, i starts or stops it (◐, in
/// progress, listed first), d sets the due date and Return opens the note at the todo; the
/// row's menu has the same, with Change and Remove Due Date.
///
/// A tick shows at once: the glyph turns, with a small pop, and the text fades. The row stays
/// where it is until the ticks settle, a moment after the last, so the person sees what they did
/// and can take it back; then it moves to the done ones, or back up to the open ones.
struct TodosView: View {
    @Environment(Workspace.self) private var ws
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var newText = ""
    @State private var selected: String?
    @State private var editingDue: String?
    @State private var dueText = ""
    @State private var showDone = true
    @State private var scope = "" // the folder whose todos show, at any depth; "" is every note
    @State private var query = "" // Search todos: only the todos with these words show
    @State private var place: TodoPlace? // where a new todo goes, chosen in the field's menu; nil: by the selection
    @FocusState private var searching: Bool
    @State private var frozen: [Todo]? // the list as it stood at the first tick, while the ticks settle
    @State private var ticked: [String: Bool] = [:] // a todo just ticked → the state it was given
    @State private var after: [String: String] = [:] // a todo just ticked → the open one below it
    @State private var renamed: [String: Todo] = [:] // a todo just ticked → as nt wrote it, for the next tick
    @State private var settle: Task<Void, Never>?
    @State private var writes: Task<Void, Never>?
    @FocusState private var focus: Field?
    @Namespace private var rows
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var size
    #endif

    /// compact: an iPhone's width, where a todo's note goes under its text.
    private var compact: Bool {
        #if os(iOS)
        size == .compact
        #else
        false
        #endif
    }

    /// large: the system's text is at an accessibility size, where a row's parts go under each other.
    @Environment(\.dynamicTypeSize) private var type
    private var large: Bool { type.isAccessibilitySize }

    enum Field: Hashable { case add, list, due }

    /// shown is the list on screen: as it stood at the first tick while ticks settle, so a row
    /// just ticked stays in its place, else as nt lists it; in the scope, with the words searched.
    private var shown: [Todo] {
        let all = frozen ?? ws.todos
        let scoped = scope.isEmpty ? all : all.filter { $0.under(scope) }
        let q = query.trimmingCharacters(in: .whitespaces)
        guard !q.isEmpty else { return scoped }
        return scoped.filter { $0.text.localizedCaseInsensitiveContains(q) || source($0).localizedCaseInsensitiveContains(q) }
    }

    private func isDone(_ t: Todo) -> Bool { ticked[t.id] ?? t.done }

    var body: some View {
        let open = shown.filter { !$0.done }
        let done = shown.filter(\.done)
        ScrollViewReader { proxy in
            ScrollView {
                VStack(alignment: .leading, spacing: 0) {
                    ViewTitle(text: "Todos", below: 4)
                    summary(open)
                        .padding(.bottom, 22)
                    addField
                        .padding(.bottom, 18)
                    if open.isEmpty {
                        Text(query.isEmpty ? "Nothing open. Add a todo above, or write - [ ] in a todo.md or a note with todos: true." : "No open todo matches.")
                            .font(Brand.text(14))
                            .foregroundStyle(Brand.muted)
                            .padding(.horizontal, 10)
                    }
                    ForEach(entries(open)) { e in
                        switch e {
                        case .todo(let t): row(t, from: t.pinned)
                        case .head(_, let name):
                            Text(name)
                                .font(Brand.text(12, .semibold))
                                .foregroundStyle(Brand.muted)
                                .lineLimit(1)
                                .truncationMode(.head)
                                .padding(.horizontal, 10)
                                .padding(.top, 22)
                                .padding(.bottom, 6)
                                .accessibilityAddTraits(.isHeader)
                        case .gap:
                            Color.clear.frame(height: 12).accessibilityHidden(true)
                        }
                    }
                    if !done.isEmpty {
                        Button {
                            showDone.toggle()
                        } label: {
                            HStack(spacing: 8) {
                                Image(systemName: showDone ? "chevron.down" : "chevron.right")
                                    .font(.system(size: 9, weight: .bold))
                                Text("Done").fontWeight(.semibold)
                                Text("\(done.count)").font(Brand.mono(11))
                            }
                            .font(Brand.text(12))
                            .foregroundStyle(Brand.muted)
                            .padding(.horizontal, 10)
                            .padding(.vertical, 4)
                            .contentShape(Rectangle())
                        }
                        .buttonStyle(.plain)
                        .padding(.top, 26)
                        .padding(.bottom, 6)
                        .accessibilityValue(showDone ? "shown" : "hidden")
                        if showDone {
                            ForEach(done) { row($0, from: true) }
                        }
                    }
                }
                .frame(maxWidth: 640, alignment: .leading)
                .viewInsets(bottom: 96)
                .frame(maxWidth: .infinity)
            }
            .background(Brand.ground)
            .focusable()
            .focused($focus, equals: .list)
            .focusEffectDisabled()
            .onKeyPress(.downArrow) { move(1, open + (showDone ? done : []), proxy); return .handled }
            .onKeyPress(.upArrow) { move(-1, open + (showDone ? done : []), proxy); return .handled }
            .onKeyPress(.space) { act { tick($0) } }
            .onKeyPress(.return) { act { t in ws.go(t.rel, line: t.line) } }
            .onKeyPress("d") { act { t in startDue(t) } }
            .onKeyPress("i") { act { t in start(t) } }
            .viewToolbar("Todos", search: false)
            .searchable(text: $query, placement: searchPlacement, prompt: "Search todos")
            .searchFocused($searching)
            .onChange(of: query) { selected = nil }
            .onChange(of: ws.todoSearch) {
                if ws.todoSearch {
                    searching = true
                    ws.todoSearch = false
                }
            }
            #if os(macOS)
            .onAppear { focus = .list } // the arrows move at once, as in Calendar
            #endif
        }
    }

    /// searchPlacement puts Search todos in the Mac's toolbar and, on iPhone and iPad, under the
    /// title, as the home list's search is.
    private var searchPlacement: SearchFieldPlacement {
        #if os(macOS)
        .toolbar
        #else
        .navigationBarDrawer(displayMode: .automatic)
        #endif
    }

    private func summary(_ open: [Todo]) -> some View {
        let late = open.filter(\.late).count
        let doing = open.filter(\.inProgress).count
        var s = AttributedString("\(open.count) open")
        if doing > 0 {
            s += AttributedString(" · ")
            var d = AttributedString("\(doing) in progress")
            d.foregroundColor = Brand.accent
            s += d
        }
        if late > 0 {
            s += AttributedString(" · ")
            var l = AttributedString("\(late) late")
            l.foregroundColor = Brand.warn
            s += l
        }
        s += AttributedString(" · ")
        let layout = large ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(spacing: 0))
        return layout {
            Text(s)
            scopeMenu
        }
        .font(Brand.text(13))
        .foregroundStyle(Brand.muted)
    }

    /// scopeMenu is "from every note", or the folder kept to, as a menu of every note and the
    /// folders with open todos, each with everything under it.
    private var scopeMenu: some View {
        let all = frozen ?? ws.todos
        return Menu {
            Picker("Todos from", selection: $scope) {
                Text("every note · \(all.filter { !$0.done }.count) open").tag("")
                ForEach(Todo.scopes(all, keep: scope), id: \.folder) { s in
                    Text("\(s.folder) · \(s.open) open").tag(s.folder)
                }
            }
            .pickerStyle(.inline)
        } label: {
            HStack(spacing: 3) {
                Text(scope.isEmpty ? "from every note" : "from \(scope)")
                Image(systemName: "chevron.down")
                    .font(.system(size: 8, weight: .semibold))
            }
            .contentShape(Rectangle())
        }
        .menuIndicator(.hidden)
        #if os(macOS)
        .menuStyle(.borderlessButton)
        #else
        .buttonStyle(.plain)
        #endif
        .fixedSize()
        .onChange(of: scope) {
            selected = nil
            place = nil
        }
        .help("Keep to one folder's todos")
        .accessibilityLabel(scope.isEmpty ? "Todos from every note" : "Todos from \(scope)")
    }

    private var addField: some View {
        let layout = large ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4)) : AnyLayout(HStackLayout(spacing: 10))
        return layout {
            if !large {
                Text("+")
                    .font(Brand.text(15))
                    .foregroundStyle(Brand.muted)
                    .frame(minWidth: 20)
                    .accessibilityHidden(true)
            }
            TextField("Add a todo, e.g. Renew the certificate due:fri", text: $newText)
                .textFieldStyle(.plain)
                .font(Brand.text(15))
                .focused($focus, equals: .add)
                .onSubmit(add)
                .accessibilityLabel("New todo")
            PlaceMenu(places: TodoPlace.lists(frozen ?? ws.todos, also: [scope]), base: newBase,
                      reset: place == nil ? nil : "By the Selection") { place = $0 } label: {
                HStack(spacing: 3) {
                    Text("↵ \(target.name)")
                        .lineLimit(1)
                        .truncationMode(.head)
                    Image(systemName: "chevron.down")
                        .font(.system(size: 8, weight: .semibold))
                }
                .font(Brand.mono(11))
                .foregroundStyle(Brand.muted)
                .contentShape(Rectangle())
            }
            .menuIndicator(.hidden)
            #if os(macOS)
            .menuStyle(.borderlessButton)
            #else
            .buttonStyle(.plain)
            #endif
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: large ? .infinity : 260, alignment: large ? .leading : .trailing)
            .help("Where the todo goes: another list or section, or a new section")
            .accessibilityLabel("The todo goes to \(target.name)")
        }
        .padding(.horizontal, 12)
        .frame(minHeight: compact ? 44 : 40)
        .background(Brand.sunk, in: RoundedRectangle(cornerRadius: 8))
        .overlay(RoundedRectangle(cornerRadius: 8).stroke(Brand.line))
    }

    /// Entry is a line of the open todos: a todo, the heading of a list and section, or the gap
    /// between two paragraphs of a section.
    private enum Entry: Identifiable {
        case todo(Todo)
        case head(String, String)
        case gap(String)

        var id: String {
            switch self {
            case .todo(let t): t.id
            case .head(let at, _): "head " + at
            case .gap(let at): "gap " + at
            }
        }
    }

    /// entries are the open todos as the view lists them: the pinned ones, then the rest under
    /// their list and section, with a gap where the paragraph changes.
    private func entries(_ open: [Todo]) -> [Entry] {
        var out: [Entry] = []
        var prev: Todo?
        for t in open {
            if !t.pinned {
                if prev.map({ !$0.sameGroup(t) }) ?? true {
                    out.append(.head(t.id, t.group(note(t))))
                } else if prev?.para != t.para {
                    out.append(.gap(t.id))
                }
                prev = t
            }
            out.append(.todo(t))
        }
        return out
    }

    /// note is what to call the note a todo is in when it is no todo.md: its title.
    private func note(_ t: Todo) -> String { t.isList ? "" : ws.title(t.rel) }

    /// cursor is the todo a new one goes after: the selected one, when it is under a heading.
    private var cursor: Todo? {
        guard place == nil, let t = shown.first(where: { $0.id == selected }), !t.done, !t.pinned else { return nil }
        return t
    }

    /// target is where a todo added now goes: the place chosen, the selected todo's list and
    /// section, or Inbox in the todo.md of the folder kept to.
    private var target: (name: String, place: TodoPlace) {
        if let place { return (place.name, place) }
        if let t = cursor { return (t.group(note(t)), TodoPlace(folder: t.folder, section: t.section)) }
        let p = TodoPlace(folder: scope)
        return (p.name, p)
    }

    /// newBase is the folder whose todo.md New Section… adds to: the selected todo's list, the
    /// place chosen, or the folder kept to.
    private var newBase: String {
        if let place { return place.folder }
        if let t = cursor, t.isList { return t.folder }
        return scope
    }

    private func row(_ t: Todo, from showFrom: Bool) -> some View {
        let done = isDone(t)
        let isSelected = selected == t.id
        return HStack(spacing: 12) {
            Button {
                tick(t)
            } label: {
                Text(done ? "✓" : t.inProgress ? "◐" : "○")
                    .font(Brand.text(16))
                    .foregroundStyle(done ? Brand.ok : t.inProgress ? Brand.accent : Brand.muted)
                    .frame(minWidth: 20)
                    .keyframeAnimator(initialValue: 1.0, trigger: reduceMotion ? false : done) { glyph, scale in
                        glyph.scaleEffect(scale)
                    } keyframes: { _ in
                        KeyframeTrack {
                            CubicKeyframe(1.4, duration: 0.08)
                            SpringKeyframe(1.0, duration: 0.24, spring: .bouncy)
                        }
                    }
                    .touchTarget(12)
            }
            .buttonStyle(.plain)
            .help(done ? "Open it again" : "Mark it done")
            .accessibilityLabel(done ? "Done; open it again" : t.inProgress ? "In progress; mark it done" : "Open; mark it done")
            let text = Text(t.text)
                .font(Brand.text(15))
                .foregroundStyle(done ? Brand.muted : Brand.ink)
                .lineLimit(large ? nil : 2)
            let from = Button(t.from(note(t))) { ws.go(t.rel, line: t.line) }
                .buttonStyle(.plain)
                .font(Brand.text(compact ? 13 : 12))
                .foregroundStyle(Brand.muted)
                .lineLimit(1)
                .help("Open \(t.rel) at the todo")
            if compact || large, showFrom || large {
                VStack(alignment: .leading, spacing: 2) {
                    text
                    if showFrom { from }
                    if large, editingDue != t.id, !t.when.isEmpty { due(t) }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
            } else {
                text.frame(maxWidth: .infinity, alignment: .leading)
                if showFrom { from }
            }
            if editingDue == t.id {
                TextField("fri, +3d, none", text: $dueText)
                    .textFieldStyle(.plain)
                    .font(Brand.mono(12))
                    .frame(width: 110)
                    .focused($focus, equals: .due)
                    .onSubmit { setDue(t) }
                    .onKeyPress(.escape) { editingDue = nil; focus = .list; return .handled }
            } else if !large {
                due(t)
                    .fixedSize()
                    .frame(minWidth: 64, alignment: .trailing)
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, large ? 6 : 0)
        .frame(minHeight: compact ? showFrom ? 52 : 44 : 40)
        .background(isSelected ? Brand.accentSoft : .clear, in: RoundedRectangle(cornerRadius: 8))
        .overlay(alignment: .leading) {
            if isSelected {
                RoundedRectangle(cornerRadius: 2).fill(Brand.accent).frame(width: 3, height: 16)
            }
        }
        .animation(reduceMotion ? nil : .easeOut(duration: 0.15), value: done)
        .matchedGeometryEffect(id: t.id, in: rows)
        .contentShape(Rectangle())
        .onTapGesture {
            selected = t.id
            focus = .list
        }
        .onTapGesture(count: 2) { ws.go(t.rel, line: t.line) }
        .contextMenu {
            Button(done ? "Open Again" : "Done") { tick(t) }
            if !done { Button(t.inProgress ? "Stop" : "Start") { start(t) } }
            if !done {
                Divider()
                Button(t.due.isEmpty ? "Set Due Date…" : "Change Due Date…") { startDue(t) }
                if !t.due.isEmpty { Button("Remove Due Date") { removeDue(t) } }
            }
            Divider()
            Button("Open Note") { ws.go(t.rel, line: t.line) }
        }
        .accessibilityElement(children: .contain)
        .accessibilityLabel([t.text, t.when, source(t)].filter { !$0.isEmpty }.joined(separator: ", "))
    }

    private func due(_ t: Todo) -> some View {
        Text(t.when)
            .font(Brand.mono(12))
            .foregroundStyle(t.late ? Brand.warn : Brand.muted)
    }

    /// source is where a todo is: a todo list by its path, any other note by its title.
    private func source(_ t: Todo) -> String {
        (t.rel as NSString).lastPathComponent == "todo.md" ? t.rel : ws.title(t.rel)
    }

    /// tick checks a todo, or opens it again: the glyph turns at once and nt writes it, one
    /// write after the other. The row stays in its place until the ticks settle.
    private func tick(_ t: Todo) {
        let base = shown
        if frozen == nil { frozen = base }
        let now = !isDone(t)
        let open = base.filter { !$0.done }
        if let i = open.firstIndex(where: { $0.id == t.id }) {
            after[t.id] = open.dropFirst(i + 1).first { ticked[$0.id] == nil }?.id
        }
        withAnimation(reduceMotion ? nil : .snappy(duration: 0.15)) {
            ticked[t.id] = now == t.done ? nil : now
        }
        let before = writes
        writes = Task {
            await before?.value
            let written = await ws.setDone(renamed[t.id] ?? t, now)
            if frozen != nil { renamed[t.id] = written ?? renamed[t.id] } // once they landed, the list has it
        }
        settle?.cancel()
        settle = Task {
            try? await Task.sleep(for: .milliseconds(700))
            await writes?.value
            if !Task.isCancelled { land() }
        }
    }

    /// land lets the ticked rows go where they belong now; the selection moves from a row that
    /// left the open ones to the one that was below it.
    private func land() {
        if let s = selected, ticked[s] == true, let next = after[s] { selected = next }
        withAnimation(reduceMotion ? nil : .smooth(duration: 0.3)) {
            frozen = nil
            ticked = [:]
        }
        after = [:]
        renamed = [:]
    }

    /// settled lands the ticks now, for a change that rereads the list (a todo added, a due date).
    private func settled() async {
        settle?.cancel()
        await writes?.value
        if frozen != nil { land() }
    }

    private func add() {
        let text = newText.trimmingCharacters(in: .whitespaces)
        guard !text.isEmpty else { return }
        let after = cursor
        let to = target.place
        Task {
            await settled()
            if await ws.addTodo(text, in: to.folder, section: to.section, after: after) { newText = "" }
        }
    }

    private func move(_ d: Int, _ rows: [Todo], _ list: ScrollViewProxy) {
        guard !rows.isEmpty else { return }
        let i = rows.firstIndex { $0.id == selected } ?? (d > 0 ? -1 : rows.count)
        let id = rows[min(max(i + d, 0), rows.count - 1)].id
        selected = id
        withAnimation(reduceMotion ? nil : .easeOut(duration: 0.15)) { list.scrollTo(id) }
    }

    /// act runs f on the selected todo.
    private func act(_ f: (Todo) -> Void) -> KeyPress.Result {
        guard editingDue == nil, focus == .list, let t = shown.first(where: { $0.id == selected }) else { return .ignored }
        f(t)
        return .handled
    }

    /// start marks a todo in progress, or open again; the list is read again at once, since the
    /// row moves among the open ones.
    private func start(_ t: Todo) {
        guard !isDone(t) else { return }
        selected = t.id
        let now = !t.inProgress
        Task {
            await settled()
            await ws.setStarted(t, now)
        }
    }

    private func removeDue(_ t: Todo) {
        Task {
            await settled()
            await ws.setDue(t, "none")
        }
    }

    private func startDue(_ t: Todo) {
        guard !isDone(t) else { return }
        selected = t.id
        dueText = t.due
        editingDue = t.id
        focus = .due
    }

    private func setDue(_ t: Todo) {
        let when = dueText.trimmingCharacters(in: .whitespaces)
        editingDue = nil
        focus = .list
        guard !when.isEmpty else { return }
        Task {
            await settled()
            await ws.setDue(t, when)
        }
    }
}

extension View {
    #if os(macOS)
    /// viewToolbar is the toolbar of a view in the note's place: its name, and Search, unless
    /// the view has a search field of its own (Todos).
    func viewToolbar(_ title: String, large: Bool = true, search: Bool = true) -> some View {
        // no bar behind the toolbar: the views sit on ground under it, as the note does
        scrollEdgeEffectHidden(true, for: .top)
            .toolbarBackgroundVisibility(.hidden, for: .windowToolbar)
            .navigationTitle(title) // for the Window menu, Mission Control and VoiceOver
            .toolbar(removing: .title)
            .toolbar {
                ToolbarItem(placement: .navigation) {
                    Text(title)
                        .font(Brand.text(13, .medium))
                        .foregroundStyle(Brand.ink)
                        .padding(.horizontal, 6)
                }
                .sharedBackgroundVisibility(.hidden)
                if search {
                    ToolbarItem(placement: .primaryAction) {
                        SearchButton()
                    }
                }
            }
    }
    #else
    /// viewToolbar names a view in the navigation bar: large, or small for a view that heads
    /// itself (the calendar's month). Search is on the home list, or the view's own (Todos).
    func viewToolbar(_ title: String, large: Bool = true, search: Bool = true) -> some View {
        navigationTitle(title)
            .navigationBarTitleDisplayMode(large ? .large : .inline)
    }
    #endif

    /// viewInsets are a view's margins: narrower on an iPhone.
    func viewInsets(bottom: CGFloat) -> some View { modifier(ViewInsets(bottom: bottom)) }
}

struct ViewInsets: ViewModifier {
    let bottom: CGFloat
    #if os(iOS)
    @Environment(\.horizontalSizeClass) private var size
    #endif

    func body(content: Content) -> some View {
        #if os(iOS)
        if size == .compact {
            return content.padding(EdgeInsets(top: 4, leading: 20, bottom: bottom, trailing: 20))
        }
        #endif
        return content.padding(EdgeInsets(top: 22, leading: 40, bottom: bottom, trailing: 40))
    }
}

/// ViewTitle is a view's name above it on the Mac; on iPhone and iPad the navigation bar's large
/// title says it.
struct ViewTitle: View {
    let text: String
    var below: CGFloat = 0

    var body: some View {
        #if os(macOS)
        Text(text)
            .font(Brand.text(28, .semibold))
            .kerning(-0.3)
            .foregroundStyle(Brand.ink)
            .padding(.bottom, below)
        #endif
    }
}

#if os(macOS)
/// SearchButton opens Search (⇧⌘F).
struct SearchButton: View {
    @Environment(Workspace.self) private var ws

    var body: some View {
        Button {
            ws.askSearch()
        } label: {
            Image(systemName: "magnifyingglass")
        }
        .help("Search notes  ⇧⌘F")
        .accessibilityLabel("Search notes")
    }
}
#endif
