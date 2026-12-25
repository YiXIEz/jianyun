import Carbon
import Foundation

final class HotKeyManager {
    static let shared = HotKeyManager()

    private var sendSelectionRef: EventHotKeyRef?
    private var togglePopoverRef: EventHotKeyRef?
    private var eventHandlerRef: EventHandlerRef?

    var onSendSelection: (() -> Void)?
    var onTogglePopover: (() -> Void)?

    private init() {}

    func registerAll() {
        var eventType = EventTypeSpec(
            eventClass: OSType(kEventClassKeyboard),
            eventKind: UInt32(kEventHotKeyPressed)
        )

        let callback: EventHandlerUPP = { _, event, _ -> OSStatus in
            var hotKeyID = EventHotKeyID()
            let err = GetEventParameter(
                event,
                EventParamName(kEventParamDirectObject),
                EventParamType(typeEventHotKeyID),
                nil,
                MemoryLayout<EventHotKeyID>.size,
                nil,
                &hotKeyID
            )
            if err == noErr {
                DispatchQueue.main.async {
                    switch hotKeyID.id {
                    case 1:
                        HotKeyManager.shared.onSendSelection?()
                    case 2:
                        HotKeyManager.shared.onTogglePopover?()
                    default:
                        break
                    }
                }
            }
            return noErr
        }

        InstallEventHandler(
            GetApplicationEventTarget(),
            callback,
            1,
            &eventType,
            nil,
            &eventHandlerRef
        )

        // Option + S => Send current selection to Jianyun
        let sendID = EventHotKeyID(signature: OSType(0x4A594E31), id: 1) // 'JYN1'
        RegisterEventHotKey(
            UInt32(kVK_ANSI_S),
            UInt32(optionKey),
            sendID,
            GetApplicationEventTarget(),
            0,
            &sendSelectionRef
        )

        // Option + Space => Toggle Jianyun popover
        let toggleID = EventHotKeyID(signature: OSType(0x4A594E32), id: 2) // 'JYN2'
        RegisterEventHotKey(
            UInt32(kVK_Space),
            UInt32(optionKey),
            toggleID,
            GetApplicationEventTarget(),
            0,
            &togglePopoverRef
        )
    }

    func unregisterAll() {
        if let ref = sendSelectionRef { UnregisterEventHotKey(ref) }
        if let ref = togglePopoverRef { UnregisterEventHotKey(ref) }
        if let handler = eventHandlerRef { RemoveEventHandler(handler) }
    }
}
