import AppKit

final class StatusItemDropView: NSView {
    var onFilesDropped: (([URL]) -> Void)?

    override init(frame frameRect: NSRect) {
        super.init(frame: frameRect)
        registerForDraggedTypes([.fileURL])
    }

    required init?(coder: NSCoder) {
        fatalError("init(coder:) has not been implemented")
    }

    override func draggingEntered(_ sender: NSDraggingInfo) -> NSDragOperation {
        return .copy
    }

    override func performDragOperation(_ sender: NSDraggingInfo) -> Bool {
        guard let urls = sender.draggingPasteboard.readObjects(
            forClasses: [NSURL.self],
            options: [.urlReadingFileURLsOnly: true]
        ) as? [URL], !urls.isEmpty else {
            return false
        }
        onFilesDropped?(urls)
        return true
    }
}

@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    private var statusItem: NSStatusItem!
    private var popover: NSPopover!
    private var popoverVC: PopoverViewController!
    private var contextMenu: NSMenu!

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory)

        setupPopover()
        setupStatusItem()
        setupHotKeys()

        HUDToast.shared.show("简云已启动 · ⌥S 选中即发 · ⌥Space 面板", duration: 2.4)
    }

    func applicationWillTerminate(_ notification: Notification) {
        HotKeyManager.shared.unregisterAll()
    }

    private func setupPopover() {
        popoverVC = PopoverViewController()
        popover = NSPopover()
        popover.contentSize = NSSize(width: 440, height: 620)
        popover.behavior = .transient
        popover.contentViewController = popoverVC
    }

    private func setupStatusItem() {
        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        guard let button = statusItem.button else { return }

        if let img = NSImage(systemSymbolName: "icloud.and.arrow.up", accessibilityDescription: "简云") {
            img.isTemplate = true
            button.image = img
        } else {
            button.title = "云"
        }

        button.target = self
        button.action = #selector(handleStatusButtonClick(_:))
        button.sendAction(on: [.leftMouseUp, .rightMouseUp])

        // Support dragging files directly onto the menubar icon
        let dropView = StatusItemDropView(frame: button.bounds)
        dropView.autoresizingMask = [.width, .height]
        dropView.onFilesDropped = { urls in
            HUDToast.shared.show("正在上传 \(urls.count) 个文件...")
            Task {
                do {
                    for u in urls {
                        try await JianyunAPI.shared.uploadFile(fileURL: u)
                    }
                    await MainActor.run {
                        HUDToast.shared.show("✓ 已上传 \(urls.count) 个文件到简云")
                    }
                } catch {
                    await MainActor.run {
                        HUDToast.shared.show("上传失败：\(error.localizedDescription)")
                    }
                }
            }
        }
        button.addSubview(dropView)

        contextMenu = NSMenu()
        contextMenu.addItem(NSMenuItem(title: "打开简云面板 (⌥Space)", action: #selector(togglePopover), keyEquivalent: ""))
        contextMenu.addItem(NSMenuItem(title: "发送当前选中内容 (⌥S)", action: #selector(sendSelection), keyEquivalent: ""))
        contextMenu.addItem(.separator())
        contextMenu.addItem(NSMenuItem(title: "连接设置...", action: #selector(openSettings), keyEquivalent: ","))
        contextMenu.addItem(NSMenuItem(title: "刷新界面", action: #selector(reloadWeb), keyEquivalent: "r"))
        contextMenu.addItem(.separator())
        contextMenu.addItem(NSMenuItem(title: "退出简云", action: #selector(quitApp), keyEquivalent: "q"))
    }

    private func setupHotKeys() {
        HotKeyManager.shared.onSendSelection = {
            SelectionSender.shared.captureAndSend()
        }
        HotKeyManager.shared.onTogglePopover = { [weak self] in
            self?.togglePopover()
        }
        HotKeyManager.shared.registerAll()
    }

    @objc private func handleStatusButtonClick(_ sender: NSStatusBarButton) {
        guard let event = NSApp.currentEvent else {
            togglePopover()
            return
        }
        if event.type == .rightMouseUp {
            statusItem.menu = contextMenu
            statusItem.button?.performClick(nil)
            statusItem.menu = nil
        } else {
            togglePopover()
        }
    }

    @objc func togglePopover() {
        guard let button = statusItem.button else { return }
        if popover.isShown {
            popover.performClose(nil)
        } else {
            popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
            NSApp.activate(ignoringOtherApps: true)
        }
    }

    @objc private func sendSelection() {
        SelectionSender.shared.captureAndSend()
    }

    @objc private func reloadWeb() {
        popoverVC.reloadApp()
    }

    @objc private func openSettings() {
        let alert = NSAlert()
        alert.messageText = "简云连接设置"
        alert.informativeText = "配置服务器地址、API Token 与设备名称："
        alert.addButton(withTitle: "保存")
        alert.addButton(withTitle: "取消")

        let stack = NSStackView(frame: NSRect(x: 0, y: 0, width: 320, height: 112))
        stack.orientation = .vertical
        stack.spacing = 8
        stack.alignment = .leading

        let serverField = NSTextField(string: AppConfig.serverURL)
        serverField.placeholderString = "服务器地址，例如 http://localhost:8080"
        serverField.frame.size.width = 320

        let tokenField = NSSecureTextField(string: AppConfig.apiToken)
        tokenField.placeholderString = "API Token"
        tokenField.frame.size.width = 320

        let deviceField = NSTextField(string: AppConfig.deviceName)
        deviceField.placeholderString = "设备名称，例如 MacBook Pro"
        deviceField.frame.size.width = 320

        stack.addArrangedSubview(serverField)
        stack.addArrangedSubview(tokenField)
        stack.addArrangedSubview(deviceField)
        alert.accessoryView = stack

        NSApp.activate(ignoringOtherApps: true)
        if alert.runModal() == .alertFirstButtonReturn {
            AppConfig.serverURL = serverField.stringValue
            AppConfig.apiToken = tokenField.stringValue
            AppConfig.deviceName = deviceField.stringValue
            popoverVC.reloadApp()
            HUDToast.shared.show("✓ 设置已保存")
        }
    }

    @objc private func quitApp() {
        NSApp.terminate(nil)
    }
}
