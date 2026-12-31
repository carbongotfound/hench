// The screen on a Mac: reads and presses controls, clicks, types, takes pictures. Hench starts it when a bot first needs it,
// talks to it in lines of JSON (see Act and Seen in screen.go) and lets it go when nobody has for ten minutes.
// Most of this comes from reach-mac.
import Cocoa
import ImageIO
import UniformTypeIdentifiers

struct Act: Decodable {
    var `do`: String
    var at, text, who, say: String?
    var stand: Data?
    var from, to: Int?
    var once, light: Bool?
    var x, y, tox, toy: Double?
    var secs: Double?
    var pid: Int?
}
struct Seen: Codable {
    var text, pic, role, name, app, window, err, need: String?
    var secret, own, hands, eyes: Bool?
    var site: [String]?
    var idle, pid: Int?
    var px, py: Double?
    var wins: String?
}
struct Fail: Error { let msg: String, need: String?; init(_ m: String, need n: String? = nil) { msg = m; need = n } }

func nap(_ s: Double) { Thread.sleep(forTimeInterval: s) }
/// Which app is in front is only fresh on the main run loop.
func onMain<T>(_ f: () throws -> T) rethrows -> T { try DispatchQueue.main.sync(execute: f) }

// ---- what macOS has to allow ----

func needHands() throws { if !AXIsProcessTrusted() { throw Fail("macOS doesn't let Hench use other apps yet, so nothing was done", need: "hands") } }
func needEyes() throws { if !CGPreflightScreenCaptureAccess() { throw Fail("macOS doesn't let Hench see the screen yet, so there's no picture", need: "eyes") } }

/// Has macOS ask, with its own popup and nothing else: its button opens the settings. After an update an old switch still looks on but counts for nothing, since the app isn't signed by Apple: that one goes first.
func allow(_ what: String) {
    let home = URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
    let hands = what == "hands"
    guard !(hands ? AXIsProcessTrusted() : CGPreflightScreenCaptureAccess()) else { return }
    // macOS shows one of its popups at a time and drops the next one, and then Hench isn't in the list. So an old one goes first.
    sh("/usr/bin/killall", ["universalAccessAuthWarn"])
    sh("/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister", ["-f", home.path])  // or tccutil may say it never heard of app.hench
    sh("/usr/bin/tccutil", ["reset", hands ? "Accessibility" : "ScreenCapture", "app.hench"])
    if hands { _ = AXIsProcessTrustedWithOptions([kAXTrustedCheckOptionPrompt.takeUnretainedValue(): true] as CFDictionary) } else { CGRequestScreenCaptureAccess() }
    nap(1.5)
    if sh("/usr/bin/pgrep", ["-x", "universalAccessAuthWarn"]).code != 0 { sh("/usr/bin/open", ["x-apple.systempreferences:com.apple.preference.security?Privacy_" + (hands ? "Accessibility" : "ScreenCapture")]) }  // no popup came, so the user would be left with nothing
    sh("/usr/bin/pkill", ["-f", "HenchScreen --guide"])
    let p = Process()  // it stays next to the settings after this is done
    p.executableURL = URL(fileURLWithPath: CommandLine.arguments[0])
    p.arguments = ["--guide", what]
    p.standardInput = FileHandle.nullDevice
    p.standardOutput = FileHandle.nullDevice
    p.standardError = FileHandle.nullDevice
    try? p.run()
}

/// Floats below the settings with Hench's icon to drag into the list, which adds it and switches it on in one go. Goes on to the other
/// switch if that one's off too, and leaves when both are on or the settings are closed.
final class Guide: NSView, NSDraggingSource {
    let app = URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
    let panel = NSPanel(contentRect: NSRect(x: 0, y: 0, width: 372, height: 92), styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
    var what: String, tick = 0, held = false, asking = false, gone = 0, seen = false, done = false
    lazy var icon = NSWorkspace.shared.icon(forFile: app.path)
    var spot: NSRect { NSRect(x: 14, y: 14, width: 64, height: 64) }
    init(_ w: String) {
        what = w
        super.init(frame: NSRect(x: 0, y: 0, width: 372, height: 92))
        panel.contentView = self
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.level = .floating
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
        setAccessibilityLabel("Drag Hench into the list")
        Timer.scheduledTimer(withTimeInterval: 0.12, repeats: true) { [self] _ in beat() }
    }
    required init?(coder: NSCoder) { nil }

    /// The biggest window of System Settings, in AppKit's coordinates. Its place is known without any permission.
    func settings() -> NSRect? {
        guard let pid = NSRunningApplication.runningApplications(withBundleIdentifier: "com.apple.systempreferences").first?.processIdentifier,
            let all = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] else { return nil }
        let r = all.filter { $0[kCGWindowOwnerPID as String] as? pid_t == pid && $0[kCGWindowLayer as String] as? Int == 0 }
            .compactMap { ($0[kCGWindowBounds as String] as? NSDictionary).flatMap { CGRect(dictionaryRepresentation: $0) } }.max { $0.width * $0.height < $1.width * $1.height }
        guard let r, r.height > 200 else { return nil }
        return NSRect(x: r.minX, y: CGDisplayBounds(CGMainDisplayID()).height - r.maxY, width: r.width, height: r.height)
    }
    func beat() {
        tick += 1
        if let s = settings() {
            gone = 0
            seen = true
            let screen = NSScreen.screens.first { $0.frame.intersects(s) }?.visibleFrame ?? s, w = frame.width, h = frame.height
            let y = s.minY - h - 10 >= screen.minY ? s.minY - h - 10 : max(screen.minY, s.minY) + 14  // below it, or inside when there's no room
            panel.setFrameOrigin(NSPoint(x: min(max(s.minX + (s.width - w) / 2, screen.minX), screen.maxX - w), y: y))
            if !panel.isVisible { panel.orderFrontRegardless() }
        } else {
            gone += 1
            panel.orderOut(nil)
            if gone > (seen ? 25 : 2500) { exit(0) }  // five minutes to press the button in the popup
        }
        needsDisplay = true
        guard seen, tick % 12 == 0, !asking, !done, !held else { return }
        asking = true
        DispatchQueue.global().async { [self] in  // a new program each time, a running one never hears of it
            let s = try? JSONDecoder().decode(Seen.self, from: Data(sh(CommandLine.arguments[0], ["--allowed"]).out.utf8))
            DispatchQueue.main.async { [self] in
                asking = false
                guard let s, what == "hands" ? s.hands == true : s.eyes == true else { return }
                done = true
                let other = what == "hands" ? "eyes" : "hands"
                DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { if other == "eyes" ? s.eyes != true : s.hands != true { DispatchQueue.global().async { allow(other) } } else { exit(0) } }
            }
        }
    }

    override func acceptsFirstMouse(for _: NSEvent?) -> Bool { true }
    override func resetCursorRects() { addCursorRect(bounds, cursor: .openHand) }
    override func mouseDown(with e: NSEvent) {
        let i = NSDraggingItem(pasteboardWriter: app as NSURL)
        i.setDraggingFrame(spot, contents: icon)
        held = true
        beginDraggingSession(with: [i], event: e, source: self)
    }
    func draggingSession(_: NSDraggingSession, sourceOperationMaskFor _: NSDraggingContext) -> NSDragOperation { [.copy, .link, .generic] }
    func draggingSession(_: NSDraggingSession, endedAt _: NSPoint, operation _: NSDragOperation) { held = false }

    override func draw(_: NSRect) {
        let dark = effectiveAppearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
        let g = { (v: Double) in NSColor(white: v, alpha: 1) }
        g(dark ? 0.26 : 0.84).setFill(); NSBezierPath(roundedRect: bounds, xRadius: 18, yRadius: 18).fill()
        g(dark ? 0.135 : 1).setFill(); NSBezierPath(roundedRect: bounds.insetBy(dx: 1, dy: 1), xRadius: 17, yRadius: 17).fill()
        let still = NSWorkspace.shared.accessibilityDisplayShouldReduceMotion || done || held
        icon.draw(in: spot.offsetBy(dx: 0, dy: still ? 0 : [0, 0, 0, 0, 0, 0, 0, 3, 6, 3, 0, 3, 6, 3][tick % 14]), from: .zero, operation: .sourceOver, fraction: held ? 0.35 : 1)
        let list = what == "hands" ? "Accessibility" : "Screen Recording"
        let t = done ? ("Got it, thanks", "That's \(list) done.") : held ? ("Drop me in the list", "The one with the apps and switches.") : ("Grab me and drop me in the list above", "In there already? Just flip my switch.")
        (t.0 as NSString).draw(at: NSPoint(x: 92, y: 47), withAttributes: [.font: NSFont(name: "HenchName", size: 15) ?? .boldSystemFont(ofSize: 14), .foregroundColor: g(dark ? 0.945 : 0.11)])
        (t.1 as NSString).draw(at: NSPoint(x: 92, y: 25), withAttributes: [.font: NSFont(name: "HenchRead", size: 13) ?? .systemFont(ofSize: 12.5), .foregroundColor: g(dark ? 0.66 : 0.4)])
    }
}
var guide: Guide!

// ---- apps and windows ----

func apps() -> [NSRunningApplication] { onMain { NSWorkspace.shared.runningApplications.filter { $0.activationPolicy == .regular } } }
func front() -> NSRunningApplication? { onMain { NSWorkspace.shared.frontmostApplication } }

func app(_ name: String?) throws -> NSRunningApplication {
    guard let n = name?.lowercased(), !n.isEmpty else {
        if let f = front() { return f }
        throw Fail("no app is in front")
    }
    let all = apps()
    let same = all.filter { $0.localizedName?.lowercased() == n }  // two of the same browser: the one in front, or else one with a window
    if same.count > 1, let a = same.first(where: { $0 == front() }) ?? same.first(where: { window($0) != nil }) { return a }
    if let a = same.first ?? all.first(where: { $0.localizedName?.lowercased().contains(n) == true }) { return a }
    if let a = all.first(where: { title(of: $0).lowercased().contains(n) }) { return a }
    throw Fail("no open app called \(name!)")
}

func attr<T>(_ e: AXUIElement, _ name: String) -> T? {
    var v: CFTypeRef?
    return AXUIElementCopyAttributeValue(e, name as CFString, &v) == .success ? v as? T : nil
}
func element(_ e: AXUIElement, _ name: String) -> AXUIElement? {
    var v: CFTypeRef?
    guard AXUIElementCopyAttributeValue(e, name as CFString, &v) == .success, let v, CFGetTypeID(v) == AXUIElementGetTypeID() else { return nil }
    return (v as! AXUIElement)
}
func tree(_ a: NSRunningApplication) -> AXUIElement {
    let e = AXUIElementCreateApplication(a.processIdentifier)
    AXUIElementSetMessagingTimeout(e, 2)
    return e
}
func window(_ a: NSRunningApplication) -> AXUIElement? { let t = tree(a); return element(t, kAXFocusedWindowAttribute) ?? element(t, kAXMainWindowAttribute) ?? (attr(t, kAXWindowsAttribute) as [AXUIElement]?)?.first }
func title(of a: NSRunningApplication) -> String { window(a).flatMap { attr($0, kAXTitleAttribute) as String? } ?? "" }
func called(_ a: NSRunningApplication?) -> String {
    guard let a else { return "the desktop" }
    let n = a.localizedName ?? "an app", t = title(of: a)
    return t.isEmpty || t == n ? n : "\(t.prefix(80)) (\(n))"
}

func activate(_ a: NSRunningApplication) {
    _ = onMain { a.unhide(); return a.activate() }
    AXUIElementSetAttributeValue(tree(a), kAXFrontmostAttribute as CFString, kCFBooleanTrue)  // activate() may be refused from the background, this isn't
    if let w = window(a) {
        if attr(w, kAXMinimizedAttribute) == true { AXUIElementSetAttributeValue(w, kAXMinimizedAttribute as CFString, kCFBooleanFalse) }
        AXUIElementPerformAction(w, kAXRaiseAction as CFString)
    }
}

@discardableResult func sh(_ path: String, _ args: [String]) -> (code: Int32, out: String) {
    let p = Process(), pipe = Pipe()
    p.executableURL = URL(fileURLWithPath: path)
    p.arguments = args
    p.standardOutput = pipe
    p.standardError = pipe
    p.standardInput = FileHandle.nullDevice
    guard (try? p.run()) != nil else { return (127, "") }
    let d = pipe.fileHandleForReading.readDataToEndOfFile()
    p.waitUntilExit()
    return (p.terminationStatus, String(decoding: d, as: UTF8.self))
}

func open(_ name: String) throws {
    guard !name.isEmpty, !name.hasPrefix("-") else { throw Fail("which app?") }
    if name.hasPrefix("https://") || name.hasPrefix("http://") { sh("/usr/bin/open", [name]); nap(1); return }
    if sh("/usr/bin/open", ["-a", name]).code != 0 { throw Fail("there's no app called \(name) on this Mac") }
    for _ in 0..<40 {
        nap(0.2)
        if let a = try? app(name), a.isFinishedLaunching { activate(a); nap(0.5); return }
    }
}

// ---- controls ----

var ids: [String: AXUIElement] = [:], next = 0
let wanted = [kAXRoleAttribute, kAXSubroleAttribute, kAXTitleAttribute, kAXDescriptionAttribute, kAXValueAttribute, kAXEnabledAttribute, kAXFocusedAttribute, kAXSelectedAttribute, kAXPositionAttribute, kAXSizeAttribute, kAXChildrenAttribute, kAXPlaceholderValueAttribute] as [String]
let does: Set = ["button", "checkbox", "radiobutton", "popupbutton", "menubutton", "menuitem", "menubaritem", "link", "textfield", "textarea", "combobox", "slider", "incrementor", "tab", "row", "cell", "disclosuretriangle", "searchfield", "switch", "colorwell"]
let entry: Set = ["textfield", "textarea", "combobox", "searchfield", "checkbox", "radiobutton", "slider"]

struct Info {
    var role = "", name = "", value = "", state = "", secret = false, frame = CGRect.zero, kids: [AXUIElement] = []
}

func info(_ e: AXUIElement) -> Info? {
    var list: CFArray?
    guard AXUIElementCopyMultipleAttributeValues(e, wanted as CFArray, [], &list) == .success, let v = list as? [Any], v.count == wanted.count else { return nil }
    func s(_ i: Int) -> String { (v[i] as? String) ?? "" }
    var o = Info()
    o.role = s(0).replacingOccurrences(of: "AX", with: "").lowercased()
    let sub = s(1)
    if sub == "AXSearchField" { o.role = "searchfield" } else if sub == "AXSwitch" { o.role = "switch" } else if sub == "AXTabButton" { o.role = "tab" }
    o.secret = sub == "AXSecureTextField"
    o.name = [s(2), s(3), s(11)].first { !$0.isEmpty } ?? ""
    let on = ["checkbox", "radiobutton", "switch"].contains(o.role)
    if on { o.state = (v[4] as? NSNumber)?.boolValue == true ? " on" : " off" } else if !o.secret { o.value = (v[4] as? String) ?? (v[4] as? NSNumber)?.stringValue ?? "" }
    if o.name.isEmpty, o.role == "statictext" { o.name = o.value; o.value = "" }
    if (v[5] as? Bool) == false { o.state += " disabled" }
    if (v[6] as? Bool) == true { o.state += " focused" }
    if (v[7] as? Bool) == true { o.state += " selected" }
    let p = v[8] as CFTypeRef, z = v[9] as CFTypeRef
    if CFGetTypeID(p) == AXValueGetTypeID() { AXValueGetValue(p as! AXValue, .cgPoint, &o.frame.origin) }
    if CFGetTypeID(z) == AXValueGetTypeID() { AXValueGetValue(z as! AXValue, .cgSize, &o.frame.size) }
    o.kids = (v[10] as? [AXUIElement]) ?? []
    return o
}

func words(_ s: String) -> String { let t = s.split(whereSeparator: \.isWhitespace).joined(separator: " "); return "\"" + (t.count > 60 ? t.prefix(60) + "…" : t).replacingOccurrences(of: "\"", with: "'") + "\"" }

func scan(_ start: AXUIElement, _ query: String) -> [(AXUIElement, Info)] {
    var out: [(AXUIElement, Info)] = [], seen = 0, last = ""
    let q = query.lowercased(), stop = Date().addingTimeInterval(8)
    func walk(_ e: AXUIElement, _ deep: Int) {
        seen += 1
        guard out.count < 300, seen < 6000, deep < 60, Date() < stop, let i = info(e) else { return }
        let hits = q.isEmpty
            ? (!i.name.isEmpty && !["window", "group", "scrollbar", "splitter", "scrollarea", "splitgroup"].contains(i.role) || entry.contains(i.role)) && !(i.role == "statictext" && i.name == last)
            : i.name.lowercased().contains(q) || i.value.lowercased().contains(q) || i.role == q
        if hits, i.frame.width > 0, i.frame.height > 0 { out.append((e, i)); last = i.name }
        for k in i.kids { walk(k, deep + 1) }
    }
    walk(start, 0)
    if !q.isEmpty {
        func rank(_ i: Info) -> Int { (i.name.lowercased() == q ? 0 : 2) + (does.contains(i.role) ? 0 : 1) }
        return out.enumerated().sorted { (rank($0.element.1), $0.offset) < (rank($1.element.1), $1.offset) }.map(\.element)
    }
    return out
}

var nudged: [pid_t: Date] = [:]

/// The window to look in, plus an open menu or box that sits outside of it.
func roots(_ a: NSRunningApplication, menus: Bool) -> [AXUIElement] {
    let t = tree(a)
    AXUIElementSetAttributeValue(t, "AXManualAccessibility" as CFString, kCFBooleanTrue)  // apps made with Electron only show their controls when asked
    // Browsers hide what's in a page until they're asked like this, and then need a moment
    if let id = a.bundleIdentifier?.lowercased(), ["chrom", "edgemac", "brave", "thebrowser", "vivaldi", "opera", "comet", "firefox", "mozilla", "zen", "librewolf"].contains(where: id.contains) {
        let last = nudged[a.processIdentifier]
        if last == nil || Date().timeIntervalSince(last!) > 5 {  // Chrome waits two seconds and starts over each time it's asked, and misses it while it's still starting
            nudged[a.processIdentifier] = Date()
            AXUIElementSetAttributeValue(t, "AXEnhancedUserInterface" as CFString, kCFBooleanTrue)
            if last == nil { nap(2.3) }
        }
    }
    var r = [window(a)].compactMap { $0 }
    if menus, let bar = element(t, kAXMenuBarAttribute) { r.append(bar) }
    return r.isEmpty ? [t] : r
}

func find(_ a: Act) throws -> Seen {
    try needHands()
    let it = try app(a.at), q = (a.text ?? "").trimmingCharacters(in: .whitespaces)
    var hits = roots(it, menus: false).flatMap { scan($0, q) }
    if hits.isEmpty, q.isEmpty { nap(0.6); hits = roots(it, menus: false).flatMap { scan($0, q) } }  // Electron needs a moment the first time
    if hits.isEmpty, !q.isEmpty { hits = roots(it, menus: true).suffix(1).flatMap { scan($0, q) } }
    if ids.count > 2000 { ids = [:] }
    var s = "In \(called(it)):\n"
    for (n, (e, i)) in hits.enumerated() {
        if n == 80 { s += "and \(hits.count - n) more, search with text\n"; break }
        next += 1
        ids["e\(next)"] = e
        s += "e\(next) \(i.role)" + (i.name.isEmpty ? "" : " " + words(i.name)) + (i.value.isEmpty || i.value == i.name ? "" : " = " + words(i.value)) + i.state + "\n"
    }
    if hits.isEmpty { s += "no controls\(q.isEmpty ? "" : " like that"). Use see for what isn't a control\n" }
    if q.isEmpty {
        let other = apps().filter { $0 != it }.compactMap(\.localizedName)
        if !other.isEmpty { s += "Also open: " + other.prefix(20).joined(separator: "; ") }
    }
    return Seen(text: s.trimmingCharacters(in: .whitespacesAndNewlines))
}

func control(_ at: String?) throws -> AXUIElement {
    guard let id = at, !id.isEmpty else { throw Fail("at is missing: the id of a control, from find") }
    if let e = ids[id.lowercased()] {
        var v: CFTypeRef?
        if AXUIElementCopyAttributeValue(e, kAXRoleAttribute as CFString, &v) == .invalidUIElement { throw Fail("\(id) is gone. Use find again") }
        return e
    }
    if id.range(of: #"^e\d+$"#, options: .regularExpression) != nil { throw Fail("there's no \(id). Use find first") }
    for r in roots(try app(nil), menus: true) { if let e = scan(r, id).first { return e.0 } }
    throw Fail("no control called \(id)")
}

func center(_ e: AXUIElement) -> CGPoint? { info(e).flatMap { $0.frame.width > 0 ? CGPoint(x: $0.frame.midX, y: $0.frame.midY) : nil } }

// ---- before anything is touched: what is it about ----

/// Every page a control is in, by the address the browser gives it, and the app at the top. The whole way up, or nothing.
func pages(_ start: AXUIElement) -> ([String], AXUIElement)? {
    var e = start, urls: [String] = []
    for _ in 0..<500 {
        let role = (attr(e, kAXRoleAttribute) as String?) ?? ""
        if role == "AXWebArea" { urls.append((attr(e, "AXURL") as URL?)?.absoluteString ?? "") }  // an empty one counts too: then it isn't certain
        if role == kAXApplicationRole as String { return (urls, e) }
        guard let up = element(e, kAXParentAttribute) else { return nil }
        e = up
    }
    return nil
}

func what(_ a: Act) throws -> Seen {
    try needHands()
    var e: AXUIElement?, it = front()
    let all = AXUIElementCreateSystemWide()
    AXUIElementSetMessagingTimeout(all, 2)
    switch a.text ?? "" {
    case "press", "set": e = try control(a.at)
    case "close": it = try app(a.at)
    case "type", "key": e = it.flatMap { element(tree($0), kAXFocusedUIElementAttribute) }
    default:
        let p = try place(a.x, a.y)
        AXUIElementCopyElementAtPosition(all, Float(p.x), Float(p.y), &e)
        // the window a click lands in, for apps that don't answer
        let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
        for w in list where w[kCGWindowOwnerPID as String] as? Int != Int(getpid()) {
            guard let b = w[kCGWindowBounds as String] as? NSDictionary, let r = CGRect(dictionaryRepresentation: b), r.contains(p), let pid = w[kCGWindowOwnerPID as String] as? Int else { continue }
            it = NSRunningApplication(processIdentifier: pid_t(pid)) ?? it
            break
        }
    }
    var pid: pid_t = 0
    if let e, AXUIElementGetPid(e, &pid) == .success, let a = NSRunningApplication(processIdentifier: pid) { it = a }
    var site: [String]?
    if let e, a.text == "set" || a.text == "type", let (urls, top) = pages(e) {
        site = urls
        if AXUIElementGetPid(top, &pid) == .success, let a = NSRunningApplication(processIdentifier: pid) { it = a }  // Safari's pages are in a program of their own
    }
    if a.text == "type", let it, let f = element(all, kAXFocusedApplicationAttribute), AXUIElementGetPid(f, &pid) == .success, pid != it.processIdentifier { site = nil }  // the keyboard is really somewhere else
    var s = Seen(app: it?.localizedName ?? "", window: it.map(title) ?? "")
    s.pid = it.map { Int($0.processIdentifier) }
    s.site = site
    let path = it?.executableURL?.path ?? ""
    s.own = it?.bundleIdentifier == "app.hench" || path.contains("/Hench.app/") || path.hasSuffix("/HenchWindow")
    if let i = e.flatMap(info) {
        s.role = i.role
        s.name = i.name
        s.secret = i.secret
        // A click often lands on the words or picture inside a button
        if var up = e, !does.contains(i.role) {
            for _ in 0..<3 {
                guard let p = element(up, kAXParentAttribute), let j = info(p) else { break }
                if ["button", "link", "menuitem"].contains(j.role) { s.role = j.role; s.name = j.name.isEmpty ? i.name : j.name; break }
                up = p
            }
        }
    }
    return s
}

// ---- a picture ----

var shot: (x: Double, y: Double, scale: Double)?

func see(_ a: Act) throws -> Seen {
    try needEyes()
    let it = a.at?.isEmpty == false ? try app(a.at) : front()
    if a.at?.isEmpty == false, let it { activate(it); nap(0.3) }
    let w = it.flatMap(window).flatMap(info)?.frame ?? .zero
    var n: UInt32 = 0, ds = [CGDirectDisplayID](repeating: 0, count: 16)
    CGGetActiveDisplayList(16, &ds, &n)
    let screens = ds.prefix(Int(n)).map(CGDisplayBounds)
    var rect = screens.max { $0.intersection(w).width * $0.intersection(w).height < $1.intersection(w).width * $1.intersection(w).height } ?? CGDisplayBounds(CGMainDisplayID())
    if w == .zero { rect = CGDisplayBounds(CGMainDisplayID()) }
    if a.at?.isEmpty == false, w.width > 40, w.height > 40 { rect = rect.intersection(w).integral }
    guard rect.width > 8, rect.height > 8 else { throw Fail("there's nothing to take a picture of") }
    onMain { floater.orderOut(nil); sign.timer?.invalidate() }
    defer { showSign(a) }
    let file = NSTemporaryDirectory() + "hench-\(UUID().uuidString).png"
    defer { try? FileManager.default.removeItem(atPath: file) }
    sh("/usr/sbin/screencapture", ["-x", "-R", "\(Int(rect.minX)),\(Int(rect.minY)),\(Int(rect.width)),\(Int(rect.height))", file])
    let (pic, w0, h0) = try jpeg(file, min(1280, max(rect.width, rect.height)), 0.65)
    shot = (Double(rect.minX), Double(rect.minY), Double(rect.width) / Double(w0))
    return Seen(text: "Picture \(w0)x\(h0). In front: \(called(front()))", pic: pic)
}

func jpeg(_ file: String, _ side: CGFloat, _ quality: Double) throws -> (String, Int, Int) {
    guard let src = CGImageSourceCreateWithURL(URL(fileURLWithPath: file) as CFURL, nil),
          let img = CGImageSourceCreateThumbnailAtIndex(src, 0, [kCGImageSourceCreateThumbnailFromImageAlways: true, kCGImageSourceThumbnailMaxPixelSize: side] as CFDictionary) else { throw Fail("macOS gave no picture. The screen may be locked") }
    let data = NSMutableData()
    guard let dst = CGImageDestinationCreateWithData(data, UTType.jpeg.identifier as CFString, 1, nil) else { throw Fail("no picture") }
    CGImageDestinationAddImage(dst, img, [kCGImageDestinationLossyCompressionQuality: quality] as CFDictionary)
    guard CGImageDestinationFinalize(dst) else { throw Fail("no picture") }
    return ((data as Data).base64EncodedString(), img.width, img.height)
}

/// For someone watching along: only the window of the app the bot is in, never the screen around it, and `shot` stays as it was.
func peek(_ a: Act) throws -> Seen {
    try needEyes()
    guard let pid = a.pid, pid > 0 else { return Seen() }
    let all = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] ?? []
    // but for the bot's own: a menu or box that opens counts as something happening
    let wins = all.filter { ($0[kCGWindowOwnerName as String] as? String)?.hasPrefix("Hench") != true }.compactMap { $0[kCGWindowNumber as String] as? Int }.sorted().map(String.init).joined(separator: " ")
    for w in all where w[kCGWindowOwnerPID as String] as? Int == pid && w[kCGWindowLayer as String] as? Int == 0 {
        guard let id = w[kCGWindowNumber as String] as? Int, let b = w[kCGWindowBounds as String] as? NSDictionary, let r = CGRect(dictionaryRepresentation: b), r.width > 40, r.height > 40 else { continue }
        let file = NSTemporaryDirectory() + "hench-\(UUID().uuidString).jpg"
        defer { try? FileManager.default.removeItem(atPath: file) }
        sh("/usr/sbin/screencapture", ["-x", "-o", "-t", "jpg", "-l", "\(id)", file])
        let p = cursor()
        return Seen(pic: try jpeg(file, (a.x ?? 0) > 1000 ? a.x! : min(1000, max(r.width, r.height)), 0.55).0, px: (p.x - r.minX) / r.width, py: (p.y - r.minY) / r.height, wins: wins)
    }
    return Seen()
}

/// The app a step was in, so someone can watch it. Not always the one in front: controls can be pressed behind it.
func usedApp(_ a: Act) -> Int? {
    var it: NSRunningApplication?
    switch a.do {
    case "find", "see": it = try? app(a.at)
    case "press", "set", "read":
        var pid: pid_t = 0
        if let e = ids[(a.at ?? "").lowercased()], AXUIElementGetPid(e, &pid) == .success { it = NSRunningApplication(processIdentifier: pid) }
        fallthrough
    case "open", "focus", "close", "type", "key", "scroll", "move", "click", "double", "right", "drag": it = it ?? front()
    default: return nil
    }
    guard let it, it.bundleIdentifier != "app.hench", it.executableURL?.path.contains("/Hench.app/") != true else { return nil }
    return Int(it.processIdentifier)
}

func place(_ x: Double?, _ y: Double?) throws -> CGPoint {
    guard let s = shot else { throw Fail("x and y are places in a picture, so use see first") }
    return CGPoint(x: s.x + (x ?? 0) * s.scale, y: s.y + (y ?? 0) * s.scale)
}

// ---- mouse and keyboard ----

let source = CGEventSource(stateID: .hidSystemState)
let ours: Int64 = 0x68656e6368  // on everything a bot presses, so its own Esc isn't taken for the user's
source?.userData = ours
var keysDown: Set<CGKeyCode> = [], buttonDown: CGMouseButton?
/// So a key isn't left down when the user presses stop halfway.
func letGo() {
    for c in keysDown { CGEvent(keyboardEventSource: source, virtualKey: c, keyDown: false)?.post(tap: .cghidEventTap) }
    if let b = buttonDown { mouse(b == .right ? .rightMouseUp : .leftMouseUp, cursor(), b, clicks: 1) }
}
func cursor() -> CGPoint { CGEvent(source: nil)?.location ?? .zero }

func mouse(_ type: CGEventType, _ p: CGPoint, _ b: CGMouseButton = .left, clicks: Int64 = 0, from: CGPoint? = nil) {
    guard let e = CGEvent(mouseEventSource: source, mouseType: type, mouseCursorPosition: p, mouseButton: b) else { return }
    if clicks > 0 { e.setIntegerValueField(.mouseEventClickState, value: clicks) }
    if let f = from {  // games read how far it moved, not where it is
        e.setIntegerValueField(.mouseEventDeltaX, value: Int64((p.x - f.x).rounded()))
        e.setIntegerValueField(.mouseEventDeltaY, value: Int64((p.y - f.y).rounded()))
    }
    if type == .leftMouseDown || type == .rightMouseDown { buttonDown = b } else if type == .leftMouseUp || type == .rightMouseUp { buttonDown = nil }
    e.post(tap: .cghidEventTap)
}
var whose = ""  // the bot this step is for
/// It swings wide, never the same way twice, goes a little too far and settles. trip in screen.go says why, and is the same.
func glide(_ to: CGPoint) {
    let a = cursor(), dx: Double = to.x - a.x, dy: Double = to.y - a.y, far: Double = hypot(dx, dy)
    guard far >= 4 else { mouse(.mouseMoved, to, from: a); return }
    var mine: Double = 0
    for c in whose.utf8 { mine = fmod(mine * 31 + Double(c), 9973) }
    func luck(_ n: Double) -> Double { fmod(abs(sin(n)) * 43758.5453, 1) }
    let here: Double = a.x.rounded() + a.y.rounded() * 3 + to.x.rounded() * 7 + to.y.rounded() * 13
    let top: Double = min(a.y, to.y), low: Double = max(a.y, to.y)
    let part: Double = 0.3 + 0.25 * luck(mine + 2) + 0.2 * luck(here + 1)
    var wide: Double = min(far * part, 320)
    let under = top < 140 || (low < 500 && luck(here + 2) < 0.5)
    if !under { wide = min(wide, (top - 40) * 1.3) }
    if under != (dx < 0) { wide = -wide }
    let a1: Double = 0.1 + 0.3 * luck(here + 3), a2: Double = 0.55 + 0.35 * luck(here + 4)
    let s1: Double = 0.45 + 0.75 * luck(here + 5), s2: Double = 0.15 + 0.75 * luck(here + 6)
    let past: Double = min(far * 0.05, 26) * (0.35 + 0.8 * luck(mine + 3)) / far
    let secs: Double = min(0.2 + far / 3200, 0.55) * (0.9 + 0.25 * luck(here + 7))
    let n = max(2, Int(secs * 100))
    var prev = a
    for i in 1...n {
        let u: Double = Double(i) / Double(n), run: Double = pow(min(u / 0.86, 1), 1.5)
        let t: Double = 1 - pow(1 - run, 2.4), r: Double = 1 - t
        let one: Double = 3 * r * r * t, two: Double = 3 * r * t * t, three: Double = t * t * t  // a cubic Bezier
        let over: Double = u > 0.55 ? past * pow(sin(Double.pi * (u - 0.55) / 0.45), 2) : 0
        func at(_ from: Double, _ d: Double, _ side: Double) -> Double {
            let first: Double = one * (d * a1 + side * s1), second: Double = two * (d * a2 + side * s2)
            return from + first + second + (three + over) * d
        }
        var p = to
        if i < n { p = CGPoint(x: at(a.x, dx, dy * wide / far), y: max(at(a.y, dy, -dx * wide / far), min(top, 40))) }
        mouse(.mouseMoved, p, from: prev)
        prev = p
        nap(secs / Double(n))
    }
}
/// Straight, it may be a line that's drawn, but it slows down where it lets go.
func pull(_ to: CGPoint, _ b: CGMouseButton) {
    let a = cursor()
    var prev = a
    for i in 1...30 {
        let t = 1 - pow(1 - Double(i) / 30, 2), p = i == 30 ? to : CGPoint(x: a.x + (to.x - a.x) * t, y: a.y + (to.y - a.y) * t)
        mouse(b == .right ? .rightMouseDragged : .leftMouseDragged, p, b, from: prev)
        prev = p
        nap(0.013)
    }
}
func click(_ p: CGPoint, _ b: CGMouseButton = .left, count: Int = 1) {
    glide(p)
    for i in 1...count {
        mouse(b == .right ? .rightMouseDown : .leftMouseDown, p, b, clicks: Int64(i)); nap(0.05)
        mouse(b == .right ? .rightMouseUp : .leftMouseUp, p, b, clicks: Int64(i)); nap(0.05)
    }
}

let codes: [String: CGKeyCode] = [
    "a": 0, "s": 1, "d": 2, "f": 3, "h": 4, "g": 5, "z": 6, "x": 7, "c": 8, "v": 9, "b": 11, "q": 12, "w": 13, "e": 14, "r": 15,
    "y": 16, "t": 17, "1": 18, "2": 19, "3": 20, "4": 21, "6": 22, "5": 23, "=": 24, "9": 25, "7": 26, "-": 27, "8": 28, "0": 29,
    "]": 30, "o": 31, "u": 32, "[": 33, "i": 34, "p": 35, "enter": 36, "l": 37, "j": 38, "'": 39, "k": 40, ";": 41,
    "\\": 42, "comma": 43, "/": 44, "n": 45, "m": 46, ".": 47, "tab": 48, "space": 49, "`": 50, "backspace": 51,
    "escape": 53, "cmd": 55, "shift": 56, "capslock": 57, "alt": 58, "ctrl": 59, "f5": 96, "f6": 97, "f7": 98, "f3": 99,
    "f8": 100, "f9": 101, "f11": 103, "f10": 109, "f12": 111, "home": 115, "pageup": 116, "delete": 117, "f4": 118,
    "end": 119, "f2": 120, "pagedown": 121, "f1": 122, "left": 123, "right": 124, "down": 125, "up": 126,
]
let flags: [String: CGEventFlags] = ["cmd": .maskCommand, "shift": .maskShift, "alt": .maskAlternate, "ctrl": .maskControl]

/// "cmd+shift+t", or plain keys held together, like "w+space" in a game. Hench already sorted out the names.
func press(_ names: [String], _ secs: Double) throws {
    let ks = try names.map { n -> (String, CGKeyCode) in
        guard let c = codes[n] else { throw Fail("there's no key called \(n)") }
        return (n, c)
    }
    var held: CGEventFlags = []
    func key(_ c: CGKeyCode, _ down: Bool) {
        let e = CGEvent(keyboardEventSource: source, virtualKey: c, keyDown: down)
        e?.flags = held
        if down { keysDown.insert(c) } else { keysDown.remove(c) }
        e?.post(tap: .cghidEventTap)
    }
    for (n, c) in ks { if let f = flags[n] { held.insert(f) }; key(c, true) }
    nap(min(max(secs, 0.04), 20))
    for (n, c) in ks.reversed() { if let f = flags[n] { held.remove(f) }; key(c, false) }
}

func type(_ s: String) throws {
    let wait = min(max(2.5 / Double(max(s.count, 1)), 0.008), 0.022)  // pace in screen.go
    for ch in s {
        if ch.isNewline { try press(["enter"], 0); continue }
        if ch == "\t" { try press(["tab"], 0); continue }
        let u = Array(String(ch).utf16)
        for down in [true, false] {
            let e = CGEvent(keyboardEventSource: source, virtualKey: 0, keyDown: down)
            e?.flags = []
            e?.keyboardSetUnicodeString(stringLength: u.count, unicodeString: u)
            e?.post(tap: .cghidEventTap)
        }
        nap(wait)
    }
}

// ---- the bot next to the pointer ----

// It walks to where it works on its own bit of hill. ui/stand.js drew it: one strip of 30 cells, 24 by 28, with the pointer,
// a bit of snow and then its moves. The same thing for Windows is in screen_windows.go.
let cellW = 24.0, cellH = 28.0, k = 2.0

final class Figure: NSView {
    var strip: CGImage?, raw: Data?, who = "", say = "", from = 2, to = 3, once = false, light = false
    var at = CGPoint.zero, goal = CGPoint.zero  // the spot it stands by and where the mouse is, from the top left of the main screen
    var tick = 0, on = false, seen = Date(), last = -1
    var calm: Bool { NSWorkspace.shared.accessibilityDisplayShouldReduceMotion }
    let name = NSFont(name: "HenchName", size: 12) ?? .systemFont(ofSize: 11.5, weight: .semibold), read = NSFont(name: "HenchRead", size: 12) ?? .systemFont(ofSize: 11.5, weight: .medium)
    override var isFlipped: Bool { true }

    var cell: Int {
        if at != goal { return 24 + tick / 2 % 2 }  // walking
        if once && tick > to - from || from == 2 || to < from { return 2 + tick / 9 % 2 }
        return from + tick % (to - from + 1)
    }

    var whoSize = NSSize.zero, saySize = NSSize.zero, tip = CGPoint.zero, body = CGRect.zero, box = CGRect.zero
    /// Right of and below the pointer, or to the other side where the screen ends. Returns the size of it all.
    func arrange() -> CGSize {
        whoSize = (who as NSString).size(withAttributes: [.font: name])
        saySize = say.isEmpty ? .zero : (say as NSString).size(withAttributes: [.font: read])
        let b = strip == nil ? CGSize(width: 0, height: 28) : CGSize(width: cellW * k, height: cellH * k)
        let x = CGSize(width: ceil(whoSize.width) + (say.isEmpty ? 0 : 6 + ceil(saySize.width)) + 18, height: 24)
        let w = b.width + 4 + x.width, h = b.height
        var n: UInt32 = 0, d: CGDirectDisplayID = 0
        CGGetDisplaysWithPoint(goal, 1, &d, &n)
        let screen = CGDisplayBounds(n > 0 ? d : CGMainDisplayID())
        let left = goal.x + 14 + w > screen.maxX, above = goal.y + 16 + h > screen.maxY
        let o = CGPoint(x: left ? -4 - w : 14, y: above ? -4 - h : 16)
        tip = CGPoint(x: -o.x, y: -o.y)
        body = CGRect(origin: CGPoint(x: left ? x.width + 4 : 0, y: 0), size: b)
        box = CGRect(origin: CGPoint(x: left ? 0 : b.width + 4, y: max(0, b.height - 10 - x.height) / 2 + 4), size: x)
        return CGSize(width: w, height: h)
    }

    func stamp(_ n: Int, _ at: CGPoint, wide: Double = cellW, top: Double = 0) {
        guard let c = strip?.cropping(to: CGRect(x: Double(n) * cellW, y: top, width: wide, height: cellH - top)) else { return }
        NSImage(cgImage: c, size: .zero).draw(in: CGRect(x: at.x, y: at.y, width: wide * k, height: (cellH - top) * k), from: .zero, operation: .sourceOver, fraction: 1, respectFlipped: true, hints: [.interpolation: NSImageInterpolation.none.rawValue])
    }
    func round(_ r: CGRect, _ rad: Double, _ rgb: Int) {
        NSColor(red: Double(rgb >> 16) / 255, green: Double(rgb >> 8 & 255) / 255, blue: Double(rgb & 255) / 255, alpha: 1).setFill()
        NSBezierPath(roundedRect: r, xRadius: rad, yRadius: rad).fill()
    }

    override func draw(_: NSRect) {
        NSGraphicsContext.current?.imageInterpolation = .none
        if strip != nil { stamp(cell, body.origin) }
        round(box, 9, light ? 0xd9dce0 : 0x3d4047)
        round(box.insetBy(dx: 1, dy: 1), 8, light ? 0xffffff : 0x26282c)
        let ink = light ? NSColor(red: 0.11, green: 0.118, blue: 0.133, alpha: 1) : NSColor(red: 0.945, green: 0.945, blue: 0.937, alpha: 1)
        (who as NSString).draw(at: CGPoint(x: box.minX + 9, y: box.midY - whoSize.height / 2), withAttributes: [.font: name, .foregroundColor: ink])
        (say as NSString).draw(at: CGPoint(x: box.minX + 15 + ceil(whoSize.width), y: box.midY - saySize.height / 2), withAttributes: [.font: read, .foregroundColor: ink.withAlphaComponent(0.75)])
        var x = 9.0
        while strip != nil, x + k <= box.width - 9 {
            let foot: Double = Double(box.minY) - 3.0 * k + 1.0
            stamp(1, CGPoint(x: Double(box.minX) + x, y: foot), wide: min(cellW, floor((box.width - 9 - x) / k)), top: cellH - 4)
            x += cellW * k
        }
    }

    func take(_ a: Act) {
        if raw != a.stand {
            raw = a.stand
            strip = a.stand.flatMap { CGImageSourceCreateWithData($0 as CFData, nil) }.flatMap { CGImageSourceCreateImageAtIndex($0, 0, nil) }
            if let s = strip, s.width != 720 || s.height != 28 { strip = nil }
        }
        who = String((a.who ?? "").prefix(24)); say = String((a.say ?? "").prefix(48))
        from = a.from ?? 2; to = a.to ?? 3; once = a.once == true; light = a.light == true
        tick = 0; seen = Date(); last = -1
    }
    func place() {
        let size = arrange(), top = CGDisplayBounds(CGMainDisplayID()).height, hop = at == goal ? 0 : Double(tick % 2) * 2
        floater.setFrame(NSRect(x: (at.x - tip.x).rounded(), y: (top - at.y + tip.y - size.height + hop).rounded(), width: ceil(size.width), height: ceil(size.height)), display: true)
        needsDisplay = true
        floater.orderFrontRegardless()
    }
    var beat = Date(), timer: Timer?
    func run() {
        timer?.invalidate()
        timer = Timer.scheduledTimer(withTimeInterval: 1 / 60, repeats: true) { [self] t in
            // it thinks between steps and stays for that. After waving it goes
            guard on, -seen.timeIntervalSinceNow < (from == 26 ? 2 : 25) else { on = false; floater.orderOut(nil); t.invalidate(); return }
            goal = cursor()
            let d = hypot(goal.x - at.x, goal.y - at.y), step = max(14, d * 0.22), was = at
            at = d > step && !calm ? CGPoint(x: at.x + (goal.x - at.x) / d * step, y: at.y + (goal.y - at.y) / d * step) : goal
            if -beat.timeIntervalSinceNow > 0.105, !calm { beat = Date(); tick += 1 }
            if was != at || cell != last { last = cell; place() }
        }
    }
}
var sign: Figure!, floater: NSPanel!

func showSign(_ a: Act) {
    guard a.who?.isEmpty == false else { return }
    onMain {
        sign.take(a)
        sign.goal = cursor()
        if !sign.on || sign.calm { sign.at = sign.goal }
        sign.on = true
        sign.place()
        sign.run()
    }
}

// ---- one step ----

func run(_ a: Act) throws -> Seen {
    whose = a.who ?? ""
    let name = [a.at, a.text].compactMap { $0 }.first { !$0.isEmpty } ?? ""
    switch a.do {
    case "idle":
        let any = CGEventType(rawValue: ~0)!
        return Seen(idle: Int(CGEventSource.secondsSinceLastEventType(.hidSystemState, eventType: any) * 1000))
    case "what": return try what(a)
    case "find": showSign(a); return try find(a)
    case "see": return try see(a)
    case "peek": return try peek(a)
    case "bye":
        onMain { if sign.on { sign.take(a); sign.place(); sign.run() } }
        return Seen()
    case "read":
        try needHands()
        let e = try control(a.at)
        guard let i = info(e) else { throw Fail("that control doesn't answer") }
        if i.secret { return Seen(text: "a password box") }
        let v = (attr(e, kAXValueAttribute) as String?) ?? ""
        return Seen(text: "\(i.role) \(i.name)\n\(v.prefix(6000))\(i.state)".trimmingCharacters(in: .whitespacesAndNewlines))
    default: try needHands()
    }
    switch a.do {
    case "open": try open(name)
    case "focus": activate(try app(name))
    case "close":
        guard let w = window(try app(name)), let b = element(w, kAXCloseButtonAttribute) else { throw Fail("that window has no close button") }
        AXUIElementPerformAction(b, kAXPressAction as CFString)
    case "press":
        let e = try control(a.at), p = center(e)
        showSign(a)
        let r = AXUIElementPerformAction(e, kAXPressAction as CFString)
        if r != .success, r != .cannotComplete {  // cannotComplete: it opened a box and is waiting for that
            guard let p else { throw Fail("that control can't be pressed") }
            click(p)
        }
    case "set":
        let e = try control(a.at), p = center(e)
        showSign(a)
        AXUIElementSetAttributeValue(e, kAXFocusedAttribute as CFString, kCFBooleanTrue)
        AXUIElementSetAttributeValue(e, kAXValueAttribute as CFString, (a.text ?? "") as CFString)
        nap(0.1)
        if (attr(e, kAXValueAttribute) as String?) != a.text {  // web pages and some apps only take real typing
            if let p { click(p) }
            try press(["cmd", "a"], 0)
            nap(0.05)
            try type(a.text ?? "")
        }
    case "hold":  // gives a box the keyboard, for fill
        let e = try control(a.at)
        var pid: pid_t = 0
        if let (_, top) = pages(e), AXUIElementGetPid(top, &pid) == .success, let it = NSRunningApplication(processIdentifier: pid) {
            activate(it)
            for _ in 0..<10 where front() != it { nap(0.15) }
        }
        if let w = element(e, kAXWindowAttribute) { AXUIElementPerformAction(w, kAXRaiseAction as CFString) }
        nap(0.3)
        showSign(a)
        // a real click, or a popup of macOS keeps the keyboard while the browser says the box has it. Only if the box is what's on top there
        guard let p = center(e) else { throw Fail("that box isn't on the screen, so nothing was filled in. Scroll to it first") }
        var on = false, other = "something"
        for _ in 0..<5 where !on {  // Chrome only knows after being asked once
            var hit: AXUIElement?
            AXUIElementCopyElementAtPosition(AXUIElementCreateSystemWide(), Float(p.x), Float(p.y), &hit)
            if let h = hit, AXUIElementGetPid(h, &pid) == .success { other = NSRunningApplication(processIdentifier: pid)?.localizedName ?? other }
            for _ in 0..<6 {
                guard let h = hit else { break }
                if CFEqual(h, e) { on = true; break }
                hit = element(h, kAXParentAttribute)
            }
            if !on { nap(0.2) }
        }
        if !on { throw Fail("\(other) is in front of that box, so nothing was filled in. Look with see") }
        click(p)
        nap(0.15)
        AXUIElementSetAttributeValue(e, kAXFocusedAttribute as CFString, kCFBooleanTrue)
    case "type":
        showSign(a)
        try type(a.text ?? "")
    case "key":
        showSign(a)
        for c in (a.text ?? "").split(separator: ",") { try press(c.split(separator: "+").map(String.init), a.secs ?? 0); nap(0.04) }
    case "scroll":
        if (a.x ?? 0) != 0 || (a.y ?? 0) != 0 { glide(try place(a.x, a.y)) }
        showSign(a)
        let (y, x): (Int32, Int32) = ["up": (6, 0), "left": (0, 6), "right": (0, -6)][a.text ?? ""] ?? (-6, 0)
        CGEvent(scrollWheelEvent2Source: source, units: .line, wheelCount: 2, wheel1: y, wheel2: x, wheel3: 0)?.post(tap: .cghidEventTap)
    case "move" where a.at?.isEmpty == false:  // to a control, before it's pressed or filled in
        let p = center(try control(a.at))
        showSign(a)
        var n: UInt32 = 0
        if let p, CGGetDisplaysWithPoint(p, 0, nil, &n) == .success, n > 0 { glide(p) }
        return Seen()
    case "move", "click", "double", "right", "drag":
        let p = try place(a.x, a.y)
        showSign(a)
        switch a.do {
        case "move": glide(p)
        case "click": click(p)
        case "double": click(p, count: 2)
        case "right": click(p, .right)
        default:
            let to = try place(a.tox, a.toy), b: CGMouseButton = a.text == "right" ? .right : .left
            glide(p)
            mouse(b == .right ? .rightMouseDown : .leftMouseDown, p, b, clicks: 1); nap(0.05)
            pull(to, b); nap(0.05)
            mouse(b == .right ? .rightMouseUp : .leftMouseUp, to, b, clicks: 1)
        }
    default: throw Fail("this Hench can't do that yet: \(a.do)")
    }
    nap(0.25)
    return Seen(text: "ok. In front: \(called(front()))")
}

/// macOS takes this program for the whole app, so while it runs a click on Hench's icon lands here. It hands that on to Hench, or no window would open.
final class Clicked: NSObject, NSApplicationDelegate {
    func applicationShouldHandleReopen(_: NSApplication, hasVisibleWindows _: Bool) -> Bool {
        _ = try? Process.run(URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent().appendingPathComponent("Hench"), arguments: [])
        return false
    }
}
let clicked = Clicked()

/// Says so when someone presses Esc twice, see escaped in plat_unix.go. Runs next to the one that works, and goes when Hench does.
if CommandLine.arguments.dropFirst().first == "--esc" {
    guard AXIsProcessTrusted() else { exit(1) }  // macOS would never tell it about a key
    var last = 0.0
    NSApplication.shared.setActivationPolicy(.accessory)
    NSApplication.shared.delegate = clicked
    NSEvent.addGlobalMonitorForEvents(matching: .keyDown) { e in
        guard e.keyCode == 53, !e.isARepeat, e.cgEvent?.getIntegerValueField(.eventSourceUserData) != ours else { return }
        if e.timestamp - last < 0.6 { print("esc"); exit(0) }
        last = e.timestamp
    }
    Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { _ in if getppid() == 1 { exit(1) } }
    NSApplication.shared.run()
}

// Asked on its own, see allowed in plat_unix.go
if CommandLine.arguments.count > 1, CommandLine.arguments[1] != "--guide" {
    if CommandLine.arguments.count > 2 { allow(CommandLine.arguments[2]) }
    print(String(decoding: try! JSONEncoder().encode(Seen(hands: AXIsProcessTrusted(), eyes: CGPreflightScreenCaptureAccess())), as: UTF8.self))
    exit(0)
}

let nsapp = NSApplication.shared
nsapp.setActivationPolicy(.accessory)
nsapp.delegate = clicked
for f in ["name", "sans"] { CTFontManagerRegisterFontsForURL(URL(fileURLWithPath: CommandLine.arguments[0]).deletingLastPathComponent().appendingPathComponent("../Resources/\(f).ttf").standardizedFileURL as CFURL, .process, nil) }
if CommandLine.arguments.count > 2 {
    guide = Guide(CommandLine.arguments[2])
    DispatchQueue.main.asyncAfter(deadline: .now() + 600) { exit(0) }
    nsapp.run()
}
sign = Figure()
floater = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: false)
floater.contentView = sign
floater.isOpaque = false
floater.backgroundColor = .clear
floater.level = .screenSaver
floater.ignoresMouseEvents = true
floater.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary]

signal(SIGTERM, SIG_IGN)
let stop = DispatchSource.makeSignalSource(signal: SIGTERM, queue: .main)
stop.setEventHandler { letGo(); exit(0) }
stop.resume()

setvbuf(stdout, nil, _IOLBF, 0)
Thread.detachNewThread {
    while let line = readLine() {
        autoreleasepool {
            var s = Seen()
            do {
                let a = try JSONDecoder().decode(Act.self, from: Data(line.utf8))
                s = try run(a)
                if a.do != "what" { s.pid = usedApp(a) }
            } catch {
                let f = error as? Fail
                s = f?.need == nil ? Seen(err: f?.msg ?? "\(error)") : Seen(text: f?.msg, need: f?.need)
            }
            print(String(decoding: (try? JSONEncoder().encode(s)) ?? Data("{}".utf8), as: UTF8.self))
        }
    }
    exit(0)
}
nsapp.run()
