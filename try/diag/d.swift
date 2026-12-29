import Cocoa
setbuf(stdout, nil)
func get(_ e: AXUIElement, _ k: String) -> Any? { var v: CFTypeRef?; let r = AXUIElementCopyAttributeValue(e, k as CFString, &v); return r == .success ? v : nil }
func dump(_ e: AXUIElement) -> (Int, Int, [String]) {
    var n = 0, web = 0, roles: [String] = []
    func w(_ e: AXUIElement, _ d: Int) { n += 1; if n > 3000 || d > 50 { return }
        let r = get(e, "AXRole") as? String ?? "?"; if r == "AXWebArea" { web += 1 }
        if web > 0 && roles.count < 14 { roles.append(r) }
        for k in (get(e, "AXChildren") as? [AXUIElement]) ?? [] { w(k, d + 1) } }
    w(e, 0); return (n, web, roles)
}
let pid = pid_t(CommandLine.arguments[1])!, how = CommandLine.arguments[2]
let t = AXUIElementCreateApplication(pid), t0 = Date()
func say(_ s: String) { print(String(format: "%5.1f ", Date().timeIntervalSince(t0)) + s) }
var ok: DarwinBoolean = false
say("trusted \(AXIsProcessTrusted()) role \(get(t, "AXRole") ?? "none") windows \((get(t, "AXWindows") as? [AXUIElement])?.count ?? -1) enhanced \(get(t, "AXEnhancedUserInterface") ?? "nil")")
for a in how.split(separator: ",").map(String.init) {
    let s = AXUIElementIsAttributeSettable(t, a as CFString, &ok); say("\(a) settable \(s.rawValue) \(ok.boolValue) set \(AXUIElementSetAttributeValue(t, a as CFString, kCFBooleanTrue).rawValue) now \(get(t, a) ?? "nil")")
}
for i in 0..<9 { if let w = (get(t, "AXWindows") as? [AXUIElement])?.first { let d = dump(w); say("window: \(d.0) things, web \(d.1) \(d.2)") } else { say("no window") }
    if i == 4 { say("again: \(AXUIElementSetAttributeValue(t, "AXEnhancedUserInterface" as CFString, kCFBooleanTrue).rawValue)") }
    usleep(2_000_000) }
