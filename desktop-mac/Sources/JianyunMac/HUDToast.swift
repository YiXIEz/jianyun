import AppKit

@MainActor
final class HUDToast {
    static let shared = HUDToast()

    private var panel: NSPanel?
    private var hideWorkItem: DispatchWorkItem?

    private init() {}

    func show(_ message: String, duration: TimeInterval = 1.8) {
        hideWorkItem?.cancel()

        let textField = NSTextField(labelWithString: message)
        textField.font = .systemFont(ofSize: 13, weight: .medium)
        textField.textColor = .white
        textField.alignment = .center
        textField.sizeToFit()

        let width = max(160, textField.frame.width + 36)
        let height: CGFloat = 38

        let container = NSVisualEffectView(frame: NSRect(x: 0, y: 0, width: width, height: height))
        container.material = .hudWindow
        container.blendingMode = .behindWindow
        container.state = .active
        container.wantsLayer = true
        container.layer?.cornerRadius = 19
        container.layer?.masksToBounds = true
        container.layer?.backgroundColor = NSColor.black.withAlphaComponent(0.75).cgColor

        textField.frame = NSRect(
            x: 18,
            y: (height - textField.frame.height) / 2,
            width: width - 36,
            height: textField.frame.height
        )
        container.addSubview(textField)

        let panel = self.panel ?? NSPanel(
            contentRect: NSRect(x: 0, y: 0, width: width, height: height),
            styleMask: [.borderless, .nonactivatingPanel],
            backing: .buffered,
            defer: false
        )
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.level = .floating
        panel.hasShadow = true
        panel.ignoresMouseEvents = true
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
        panel.contentView = container
        panel.setContentSize(NSSize(width: width, height: height))

        if let screen = NSScreen.main {
            let x = screen.visibleFrame.midX - width / 2
            let y = screen.visibleFrame.maxY - height - 28
            panel.setFrameOrigin(NSPoint(x: x, y: y))
        }

        panel.alphaValue = 1.0
        panel.orderFrontRegardless()
        self.panel = panel

        let work = DispatchWorkItem { [weak self] in
            NSAnimationContext.runAnimationGroup({ ctx in
                ctx.duration = 0.25
                self?.panel?.animator().alphaValue = 0
            }, completionHandler: {
                self?.panel?.orderOut(nil)
            })
        }
        hideWorkItem = work
        DispatchQueue.main.asyncAfter(deadline: .now() + duration, execute: work)
    }
}
