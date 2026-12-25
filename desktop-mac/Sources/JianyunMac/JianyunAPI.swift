import Foundation

enum JianyunAPIError: LocalizedError {
    case invalidURL
    case serverError(String)

    var errorDescription: String? {
        switch self {
        case .invalidURL:
            return "服务器地址无效"
        case .serverError(let msg):
            return msg
        }
    }
}

final class JianyunAPI {
    static let shared = JianyunAPI()
    private init() {}

    func sendText(_ text: String) async throws {
        guard let url = URL(string: "\(AppConfig.serverURL)/api/v1/items/text") else {
            throw JianyunAPIError.invalidURL
        }
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("Bearer \(AppConfig.apiToken)", forHTTPHeaderField: "Authorization")
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue(AppConfig.deviceName, forHTTPHeaderField: "X-Device-Name")

        let payload: [String: String] = [
            "content": text,
            "device": AppConfig.deviceName
        ]
        req.httpBody = try JSONSerialization.data(withJSONObject: payload)

        let (data, resp) = try await URLSession.shared.data(for: req)
        try validate(resp: resp, data: data)
    }

    func uploadFile(fileURL: URL) async throws {
        let data = try Data(contentsOf: fileURL)
        let filename = fileURL.lastPathComponent
        let mime = guessMimeType(for: fileURL.pathExtension)
        try await uploadData(data, filename: filename, mimeType: mime)
    }

    func uploadData(_ fileData: Data, filename: String, mimeType: String) async throws {
        guard let url = URL(string: "\(AppConfig.serverURL)/api/v1/items/upload") else {
            throw JianyunAPIError.invalidURL
        }
        let boundary = "Boundary-\(UUID().uuidString)"
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("Bearer \(AppConfig.apiToken)", forHTTPHeaderField: "Authorization")
        req.setValue("multipart/form-data; boundary=\(boundary)", forHTTPHeaderField: "Content-Type")
        req.setValue(AppConfig.deviceName, forHTTPHeaderField: "X-Device-Name")

        var body = Data()
        body.append("--\(boundary)\r\n".data(using: .utf8)!)
        body.append("Content-Disposition: form-data; name=\"device\"\r\n\r\n".data(using: .utf8)!)
        body.append("\(AppConfig.deviceName)\r\n".data(using: .utf8)!)

        body.append("--\(boundary)\r\n".data(using: .utf8)!)
        body.append("Content-Disposition: form-data; name=\"file\"; filename=\"\(filename)\"\r\n".data(using: .utf8)!)
        body.append("Content-Type: \(mimeType)\r\n\r\n".data(using: .utf8)!)
        body.append(fileData)
        body.append("\r\n--\(boundary)--\r\n".data(using: .utf8)!)

        req.httpBody = body

        let (data, resp) = try await URLSession.shared.data(for: req)
        try validate(resp: resp, data: data)
    }

    private func validate(resp: URLResponse, data: Data) throws {
        guard let http = resp as? HTTPURLResponse else {
            throw JianyunAPIError.serverError("网络响应异常")
        }
        if (200...299).contains(http.statusCode) { return }
        if http.statusCode == 401 {
            throw JianyunAPIError.serverError("API Token 认证失败")
        }
        if let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
           let errMsg = json["error"] as? String {
            throw JianyunAPIError.serverError(errMsg)
        }
        throw JianyunAPIError.serverError("上传失败 (\(http.statusCode))")
    }

    private func guessMimeType(for ext: String) -> String {
        switch ext.lowercased() {
        case "png": return "image/png"
        case "jpg", "jpeg": return "image/jpeg"
        case "gif": return "image/gif"
        case "webp": return "image/webp"
        case "pdf": return "application/pdf"
        case "txt", "md": return "text/plain"
        case "json": return "application/json"
        case "zip": return "application/zip"
        default: return "application/octet-stream"
        }
    }
}
