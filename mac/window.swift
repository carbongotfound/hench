// The Mac window: one web view on the local app, with the things a web view leaves to its owner.
// It is its own process, so closing it gives its memory back while the bots keep working.
import Cocoa
import WebKit

/// With another app in front, macOS keeps the first click for itself. On the lineup it counts, so one click is always enough. Not below it, where a button may send or allow something.
final class Page: WKWebView {
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool {
        guard let event else { return false }
        let p = convert(event.locationInWindow, from: nil)
        return (isFlipped ? p.y : bounds.height - p.y) < 172 // .rail in app.css
    }
}

final class Window: NSObject, NSApplicationDelegate, NSWindowDelegate, WKScriptMessageHandler, WKUIDelegate, WKNavigationDelegate, WKDownloadDelegate {
    let url: URL
    var window: NSWindow!
    var web: WKWebView!
    var press: NSEvent?
    init(_ url: URL) { self.url = url }

    func applicationDidFinishLaunching(_: Notification) {
        let config = WKWebViewConfiguration()
        config.userContentController.add(self, name: "hench")
        config.userContentController.addUserScript(WKUserScript(source: "window.henchMac = true; window.henchWin = d => webkit.messageHandlers.hench.postMessage(d)", injectionTime: .atDocumentStart, forMainFrameOnly: true))
        config.mediaTypesRequiringUserActionForPlayback = []
        config.preferences.isElementFullscreenEnabled = true // the full screen button on a video
        web = Page(frame: .zero, configuration: config)
        web.uiDelegate = self
        web.navigationDelegate = self
        web.setValue(false, forKey: "drawsBackground")
        window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1280, height: 820), styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView], backing: .buffered, defer: false)
        window.title = "Hench"
        window.titleVisibility = .hidden
        window.titlebarAppearsTransparent = true
        window.backgroundColor = NSColor(red: 0.09, green: 0.094, blue: 0.106, alpha: 1)
        window.minSize = NSSize(width: 480, height: 420)
        window.isReleasedWhenClosed = false
        window.contentView = web
        window.delegate = self
        window.center()
        window.setFrameAutosaveName("Hench")
        NSEvent.addLocalMonitorForEvents(matching: .leftMouseDown) { self.press = $0; return $0 }
        web.load(URLRequest(url: url))
        window.makeKeyAndOrderFront(nil)
        window.makeFirstResponder(web)
        NSApp.activate(ignoringOtherApps: true)
    }

    func applicationShouldTerminateAfterLastWindowClosed(_: NSApplication) -> Bool { true }
    func applicationShouldHandleReopen(_: NSApplication, hasVisibleWindows: Bool) -> Bool { front(); return false }
    func front() {
        window.deminiaturize(nil)
        window.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }

    // The page has no title bar of its own to drag, so it asks.
    func userContentController(_: WKUserContentController, didReceive message: WKScriptMessage) {
        switch message.body as? String {
        case "drag", "top": if let press { window.performDrag(with: press) }
        case "max": window.zoom(nil)
        default: break
        }
    }

    func webView(_: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters, initiatedByFrame _: WKFrameInfo, completionHandler done: @escaping ([URL]?) -> Void) {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = parameters.allowsMultipleSelection
        panel.beginSheetModal(for: window) { done($0 == .OK ? panel.urls : nil) }
    }

    // Only the app itself opens in here. Any other address goes to the browser.
    func webView(_: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler decide: @escaping (WKNavigationActionPolicy) -> Void) {
        if action.shouldPerformDownload { return decide(.download) }
        guard let to = action.request.url, action.targetFrame?.isMainFrame ?? true else { return decide(.allow) }
        if to.host == url.host && to.port == url.port && action.targetFrame != nil { return decide(.allow) }
        if to.scheme == "https" || to.scheme == "http" || to.scheme == "mailto" { NSWorkspace.shared.open(to) }
        decide(.cancel)
    }
    func webView(_: WKWebView, navigationAction _: WKNavigationAction, didBecome download: WKDownload) { download.delegate = self }
    func download(_: WKDownload, decideDestinationUsing _: URLResponse, suggestedFilename name: String, completionHandler done: @escaping (URL?) -> Void) {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = name
        panel.beginSheetModal(for: window) { done($0 == .OK ? panel.url : nil) }
    }
    func webViewWebContentProcessDidTerminate(_ web: WKWebView) { web.reload() }
}

// Copy, paste and friends only work through a menu.
func menu() -> NSMenu {
    let bar = NSMenu()
    func add(_ title: String, _ items: [(String, Selector, String)]) {
        let m = NSMenu(title: title), top = NSMenuItem()
        for (name, does, key) in items { m.addItem(withTitle: name, action: does, keyEquivalent: key) }
        top.submenu = m
        bar.addItem(top)
    }
    add("Hench", [("Hide Hench", #selector(NSApplication.hide(_:)), "h"), ("Close window", #selector(NSApplication.terminate(_:)), "q")])
    add("Edit", [("Undo", Selector(("undo:")), "z"), ("Redo", Selector(("redo:")), "Z"), ("Cut", #selector(NSText.cut(_:)), "x"), ("Copy", #selector(NSText.copy(_:)), "c"), ("Paste", #selector(NSText.paste(_:)), "v"), ("Select all", #selector(NSText.selectAll(_:)), "a")])
    add("Window", [("Minimize", #selector(NSWindow.performMiniaturize(_:)), "m"), ("Close", #selector(NSWindow.performClose(_:)), "w")])
    return bar
}

guard CommandLine.arguments.count == 2, let url = URL(string: CommandLine.arguments[1]) else { exit(2) }
let app = NSApplication.shared
let window = Window(url)
app.setActivationPolicy(.regular)
app.mainMenu = menu()
app.delegate = window
signal(SIGUSR1, SIG_IGN) // showWindow in plat_unix.go wants it in front
let wanted = DispatchSource.makeSignalSource(signal: SIGUSR1, queue: .main)
wanted.setEventHandler { window.front() }
wanted.resume()
app.run()
