import AppKit
import WebKit

// The launcher owns the server and never publishes its login URL on argv.
@MainActor
final class CarryOnApp: NSObject, NSApplicationDelegate, NSWindowDelegate, WKUIDelegate, WKNavigationDelegate, WKDownloadDelegate {
    private let server = Process()
    private let control = Pipe()
    private let session = Pipe()
    private let smoke = CommandLine.arguments.contains("--smoke-test")
    private var offline = true
    private var closing = false
    private var main: NSWindow?
    private var windows: [NSWindow] = []
    private var downloads: [WKDownload] = []
    private var rulesDirectory: URL?
    var result: Int32 = 0

    func applicationDidFinishLaunching(_ notification: Notification) {
        installMenu()
        NSApp.activate(ignoringOtherApps: true)
        guard let executable = Bundle.main.executableURL else { fail(); return }
        server.executableURL = executable.deletingLastPathComponent().appendingPathComponent("CarryOnServer")
        server.arguments = ["--native"]
        server.standardInput = control
        server.standardOutput = session
        server.terminationHandler = { _ in
            DispatchQueue.main.async {
                guard !self.closing else { return }
                if self.main == nil || self.smoke { self.fail() } else { NSApp.terminate(nil) }
            }
        }
        do { try server.run() } catch { fail(); return }
        let reader = session.fileHandleForReading
        DispatchQueue.global().async {
            var data = Data()
            while data.count < 4096 {
                let part = reader.availableData
                if part.isEmpty { break }
                data.append(part)
                if data.contains(10) { break }
            }
            let line = String(decoding: data.prefix(while: { $0 != 10 }), as: UTF8.self)
            DispatchQueue.main.async { self.start(line) }
        }
        if smoke {
            DispatchQueue.main.asyncAfter(deadline: .now()+45) { self.fail() }
        }
    }

    private func fail() {
        guard !closing else { return }
        closing = true
        result = 1
        if !smoke {
            let alert = NSAlert()
            alert.messageText = "CarryOnDrive kan niet starten"
            let data = Bundle.main.bundleURL.deletingLastPathComponent().appendingPathComponent("CarryOnData")
            var directory: ObjCBool = false
            if !FileManager.default.fileExists(atPath: data.path, isDirectory: &directory) {
                alert.informativeText = "CarryOnDrive kan de map CarryOnData niet aanmaken. Zet de app in een beschrijfbare map en controleer de toegangsrechten."
            } else if !directory.boolValue {
                alert.informativeText = "Er staat al een bestand met de naam CarryOnData. Gebruik een andere map."
            } else {
                alert.informativeText = "Controleer of de schijf is aangesloten en of CarryOnDrive al actief is."
            }
            alert.runModal()
        }
        NSApp.terminate(nil)
    }

    private func start(_ line: String) {
        guard !closing else { return }
        let fields = line.split(separator: " ", maxSplits: 1)
        guard fields.count == 2, ["OFFLINE","ONLINE"].contains(String(fields[0])),
              let url = URL(string: String(fields[1])), url.scheme == "http", url.host == "127.0.0.1",
              url.port != nil, url.user == nil, url.password == nil, url.fragment?.isEmpty == false else { fail(); return }
        offline = fields[0] == "OFFLINE"
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        if offline {
            // Cover subresources as well as top-level links. Keep compiled rules out of the user's profile.
            let folder = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
            do { try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700]) }
            catch { fail(); return }
            rulesDirectory = folder
            let rules = #"""
            [{"trigger":{"url-filter":"^https?://"},"action":{"type":"block"}},
             {"trigger":{"url-filter":"^wss?://"},"action":{"type":"block"}},
             {"trigger":{"url-filter":"^https?://127[.]0[.]0[.]1(:[0-9]+)?/"},"action":{"type":"ignore-previous-rules"}},
             {"trigger":{"url-filter":"^https?://localhost(:[0-9]+)?/"},"action":{"type":"ignore-previous-rules"}},
             {"trigger":{"url-filter":"^wss?://127[.]0[.]0[.]1(:[0-9]+)?/"},"action":{"type":"ignore-previous-rules"}},
             {"trigger":{"url-filter":"^wss?://localhost(:[0-9]+)?/"},"action":{"type":"ignore-previous-rules"}}]
            """#
            WKContentRuleListStore(url: folder).compileContentRuleList(forIdentifier: "offline", encodedContentRuleList: rules) { list, _ in
                guard let list = list else { self.fail(); return }
                config.userContentController.add(list)
                self.display(config, url)
            }
        } else { display(config, url) }
    }

    private func display(_ config: WKWebViewConfiguration, _ url: URL) {
        let view = makeView(config)
        main = view.window
        view.load(URLRequest(url: url))
        if smoke { checkView(view) }
    }

    private func checkView(_ view: WKWebView) {
        guard !closing else { return }
        let check = CommandLine.arguments.contains("--check-welcome") ? "Boolean(document.querySelector('header.intro'))" : "Boolean(document.getElementById('app')?.childElementCount)"
        view.evaluateJavaScript(check) { value, _ in
            if value as? Bool == true {
                let count = self.windows.count
                self.main?.orderOut(nil)
                _ = self.applicationShouldHandleReopen(NSApp, hasVisibleWindows: false)
                guard count == 1, self.windows.count == count, self.main?.isVisible == true, view.window === self.main else { self.fail(); return }
                print("PASS CarryOnDrive web app loaded; Dock reopen reused main window")
                fflush(stdout)
                NSApp.terminate(nil)
            } else {
                DispatchQueue.main.asyncAfter(deadline: .now()+0.3) { self.checkView(view) }
            }
        }
    }

    private func makeView(_ config: WKWebViewConfiguration) -> WKWebView {
        let screen = NSScreen.main?.visibleFrame.size ?? NSSize(width: 1280, height: 900)
        let rect = NSRect(x: 0, y: 0, width: min(1280, screen.width*0.94), height: min(920, screen.height*0.93))
        let window = NSWindow(contentRect: rect, styleMask: [.titled,.resizable,.closable,.miniaturizable], backing: .buffered, defer: false)
        let view = WKWebView(frame: rect, configuration: config)
        view.uiDelegate = self
        view.navigationDelegate = self
        window.delegate = self
        window.title = "CarryOnDrive"
        window.isReleasedWhenClosed = false
        window.contentView = view
        window.center()
        windows.append(window)
        window.makeKeyAndOrderFront(nil)
        window.makeFirstResponder(view)
        return view
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        main?.deminiaturize(nil)
        main?.makeKeyAndOrderFront(nil)
        return false
    }
    func windowWillClose(_ notification: Notification) {
        guard let window = notification.object as? NSWindow else { return }
        windows.removeAll { $0 === window }
        if window === main && !closing { NSApp.terminate(nil) }
    }
    func applicationWillTerminate(_ notification: Notification) {
        closing = true
        try? control.fileHandleForWriting.close()
        if server.isRunning { server.waitUntilExit() }
        if let folder = rulesDirectory { try? FileManager.default.removeItem(at: folder) }
        if result != 0 { exit(result) }
    }

    private func installMenu() {
        let bar = NSMenu()
        func menu(_ title: String, _ items: [(String,String,String)]) {
            let group = NSMenu(title: title)
            bar.addItem(withTitle: title, action: nil, keyEquivalent: "").submenu = group
            for (name, action, key) in items {
                group.addItem(withTitle: name, action: Selector(action), keyEquivalent: key)
            }
        }
        menu("CarryOnDrive", [("Verberg CarryOnDrive","hide:","h"),("Stop CarryOnDrive","terminate:","q")])
        menu("Bewerken", [("Herstel","undo:","z"),("Opnieuw","redo:","Z"),("Knip","cut:","x"),("Kopieer","copy:","c"),("Plak","paste:","v"),("Selecteer alles","selectAll:","a")])
        menu("Venster", [("Minimaliseer","performMiniaturize:","m"),("Sluit","performClose:","w")])
        NSApp.mainMenu = bar
    }

    func webView(_ view: WKWebView, createWebViewWith configuration: WKWebViewConfiguration, for navigationAction: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        makeView(configuration)
    }
    func webViewDidClose(_ view: WKWebView) { view.window?.close() }
    func webView(_ view: WKWebView, decidePolicyFor action: WKNavigationAction, decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let url = action.request.url, let scheme = url.scheme else { decisionHandler(.cancel); return }
        if ["http","https"].contains(scheme) {
            if !["127.0.0.1","localhost","::1"].contains(url.host ?? "") {
                if !offline && action.navigationType == .linkActivated { NSWorkspace.shared.open(url) }
                decisionHandler(.cancel)
                return
            }
        } else if !["about","data","blob"].contains(scheme) { decisionHandler(.cancel); return }
        decisionHandler(action.shouldPerformDownload ? .download : .allow)
    }
    func webView(_ view: WKWebView, decidePolicyFor response: WKNavigationResponse, decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
        let disposition = (response.response as? HTTPURLResponse)?.value(forHTTPHeaderField: "Content-Disposition")
        decisionHandler(response.canShowMIMEType && disposition?.lowercased().hasPrefix("attachment") != true ? .allow : .download)
    }
    func webView(_ view: WKWebView, navigationAction: WKNavigationAction, didBecome download: WKDownload) { downloads.append(download); download.delegate = self }
    func webView(_ view: WKWebView, navigationResponse: WKNavigationResponse, didBecome download: WKDownload) { downloads.append(download); download.delegate = self }
    func download(_ download: WKDownload, decideDestinationUsing response: URLResponse, suggestedFilename: String, completionHandler: @escaping (URL?) -> Void) {
        let panel = NSSavePanel()
        panel.nameFieldStringValue = (suggestedFilename as NSString).lastPathComponent
        if panel.runModal() == .OK { completionHandler(panel.url) }
        else { completionHandler(nil); downloadDidFinish(download) }
    }
    func downloadDidFinish(_ download: WKDownload) { downloads.removeAll { $0 === download } }
    func download(_ download: WKDownload, didFailWithError error: Error, resumeData: Data?) {
        downloadDidFinish(download)
        if (error as NSError).code != NSURLErrorCancelled { NSAlert(error: error).runModal() }
    }
    func webView(_ view: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = parameters.allowsMultipleSelection
        panel.canChooseDirectories = parameters.allowsDirectories
        completionHandler(panel.runModal() == .OK ? panel.urls : nil)
    }

    private func dialog(_ message: String, cancel: Bool = false) -> NSAlert {
        let alert = NSAlert()
        alert.messageText = "CarryOnDrive"
        alert.informativeText = message
        alert.addButton(withTitle: "OK")
        if cancel { alert.addButton(withTitle: "Annuleer") }
        return alert
    }
    func webView(_ view: WKWebView, runJavaScriptAlertPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
        dialog(message).runModal()
        completionHandler()
    }
    func webView(_ view: WKWebView, runJavaScriptConfirmPanelWithMessage message: String, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        completionHandler(dialog(message, cancel: true).runModal() == .alertFirstButtonReturn)
    }
    func webView(_ view: WKWebView, runJavaScriptTextInputPanelWithPrompt prompt: String, defaultText: String?, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (String?) -> Void) {
        let alert = dialog(prompt, cancel: true)
        let field = NSTextField(frame: NSRect(x: 0,y: 0,width: 340,height: 24))
        field.stringValue = defaultText ?? ""
        alert.accessoryView = field
        alert.window.initialFirstResponder = field
        completionHandler(alert.runModal() == .alertFirstButtonReturn ? field.stringValue : nil)
    }
}

MainActor.assumeIsolated {
let app = NSApplication.shared
let delegate = CarryOnApp()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
exit(delegate.result)
}
