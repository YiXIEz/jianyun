import AppKit
import ApplicationServices
import Carbon

@MainActor
final class SelectionSender {
    static let shared = SelectionSender()
    private init() {}

    /// Captures the currently selected text/files/image in the frontmost app using a temporary Cmd+C,
    /// restores the user's original clipboard immediately, and uploads the captured content to Jianyun.
    func captureAndSend() {
        let options = [kAXTrustedCheckOptionPrompt.takeUnretainedValue() as String: true] as CFDictionary
        guard AXIsProcessTrustedWithOptions(options) else {
            HUDToast.shared.show("请在「系统设置 → 辅助功能」中授予简云权限")
            return
        }

        let pb = NSPasteboard.general
        let savedItems = snapshotPasteboard(pb)
        let beforeCount = pb.changeCount

        simulateCommandC()

        // Wait briefly for the frontmost app to write the selection to pasteboard
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.14) { [weak self] in
            guard let self else { return }
            let changed = pb.changeCount != beforeCount

            var fileURLs: [URL] = []
            var imageData: Data?
            var textContent: String?

            if changed {
                if let urls = pb.readObjects(forClasses: [NSURL.self], options: [.urlReadingFileURLsOnly: true]) as? [URL], !urls.isEmpty {
                    fileURLs = urls
                } else if let png = pb.data(forType: .png) {
                    imageData = png
                } else if let tiff = pb.data(forType: .tiff),
                          let rep = NSBitmapImageRep(data: tiff),
                          let png = rep.representation(using: .png, properties: [:]) {
                    imageData = png
                } else if let str = pb.string(forType: .string)?.trimmingCharacters(in: .whitespacesAndNewlines), !str.isEmpty {
                    textContent = str
                }
            }

            // Always restore the user's original clipboard immediately
            self.restorePasteboard(pb, items: savedItems)

            guard changed else {
                HUDToast.shared.show("未检测到选中的内容")
                return
            }

            if !fileURLs.isEmpty {
                HUDToast.shared.show("正在上传 \(fileURLs.count) 个文件...")
                Task {
                    do {
                        for url in fileURLs {
                            try await JianyunAPI.shared.uploadFile(fileURL: url)
                        }
                        await MainActor.run {
                            HUDToast.shared.show("✓ 已发送 \(fileURLs.count) 个文件到简云")
                        }
                    } catch {
                        await MainActor.run {
                            HUDToast.shared.show("发送失败：\(error.localizedDescription)")
                        }
                    }
                }
            } else if let img = imageData {
                HUDToast.shared.show("正在上传图片...")
                Task {
                    do {
                        let name = "image-\(Int(Date().timeIntervalSince1970)).png"
                        try await JianyunAPI.shared.uploadData(img, filename: name, mimeType: "image/png")
                        await MainActor.run {
                            HUDToast.shared.show("✓ 图片已发送到简云")
                        }
                    } catch {
                        await MainActor.run {
                            HUDToast.shared.show("发送失败：\(error.localizedDescription)")
                        }
                    }
                }
            } else if let text = textContent {
                Task {
                    do {
                        try await JianyunAPI.shared.sendText(text)
                        await MainActor.run {
                            let preview = text.count > 18 ? String(text.prefix(18)) + "…" : text
                            HUDToast.shared.show("✓ 已发送：\(preview)")
                        }
                    } catch {
                        await MainActor.run {
                            HUDToast.shared.show("发送失败：\(error.localizedDescription)")
                        }
                    }
                }
            } else {
                HUDToast.shared.show("未检测到可发送的选中内容")
            }
        }
    }

    private func simulateCommandC() {
        let src = CGEventSource(stateID: .combinedSessionState)
        let keyDown = CGEvent(keyboardEventSource: src, virtualKey: CGKeyCode(kVK_ANSI_C), keyDown: true)
        keyDown?.flags = .maskCommand
        let keyUp = CGEvent(keyboardEventSource: src, virtualKey: CGKeyCode(kVK_ANSI_C), keyDown: false)
        keyUp?.flags = .maskCommand
        keyDown?.post(tap: .cghidEventTap)
        keyUp?.post(tap: .cghidEventTap)
    }

    private func snapshotPasteboard(_ pb: NSPasteboard) -> [[NSPasteboard.PasteboardType: Data]] {
        guard let items = pb.pasteboardItems else { return [] }
        return items.map { item in
            var dict: [NSPasteboard.PasteboardType: Data] = [:]
            for type in item.types {
                if let data = item.data(forType: type) {
                    dict[type] = data
                }
            }
            return dict
        }
    }

    private func restorePasteboard(_ pb: NSPasteboard, items: [[NSPasteboard.PasteboardType: Data]]) {
        pb.clearContents()
        guard !items.isEmpty else { return }
        let restored: [NSPasteboardItem] = items.map { dict in
            let item = NSPasteboardItem()
            for (type, data) in dict {
                item.setData(data, forType: type)
            }
            return item
        }
        pb.writeObjects(restored)
    }
}
