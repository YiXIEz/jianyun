import Foundation

struct AppConfig {
    private static let serverKey = "jianyun.serverURL"
    private static let tokenKey = "jianyun.apiToken"
    private static let deviceKey = "jianyun.deviceName"

    static var serverURL: String {
        get {
            let v = UserDefaults.standard.string(forKey: serverKey) ?? "http://localhost:8080"
            return v.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        }
        set {
            UserDefaults.standard.set(newValue.trimmingCharacters(in: .whitespacesAndNewlines).trimmingCharacters(in: CharacterSet(charactersIn: "/")), forKey: serverKey)
        }
    }

    static var apiToken: String {
        get {
            UserDefaults.standard.string(forKey: tokenKey) ?? "jianyun-dev-token"
        }
        set {
            UserDefaults.standard.set(newValue.trimmingCharacters(in: .whitespacesAndNewlines), forKey: tokenKey)
        }
    }

    static var deviceName: String {
        get {
            if let saved = UserDefaults.standard.string(forKey: deviceKey), !saved.isEmpty {
                return saved
            }
            return Host.current().localizedName ?? "Mac"
        }
        set {
            UserDefaults.standard.set(newValue.trimmingCharacters(in: .whitespacesAndNewlines), forKey: deviceKey)
        }
    }

    static var webAppURL: URL? {
        var comps = URLComponents(string: serverURL)
        comps?.queryItems = [
            URLQueryItem(name: "token", value: apiToken),
            URLQueryItem(name: "device", value: deviceName)
        ]
        return comps?.url
    }
}
