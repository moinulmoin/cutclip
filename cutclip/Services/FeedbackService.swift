//
//  FeedbackService.swift
//  cutclip
//
//  Sends user feedback and optional redacted diagnostic logs to cutclip-web (/api/feedback).
//

import Foundation

enum FeedbackCategory: String, CaseIterable, Identifiable, Sendable {
    case setup
    case bug
    case feature
    case other

    var id: String { rawValue }

    var label: String {
        switch self {
        case .setup: return "Setup Issue"
        case .bug: return "Bug Report"
        case .feature: return "Feature Request"
        case .other: return "Other"
        }
    }
}

enum FeedbackError: LocalizedError {
    case invalidURL
    case emptyMessage
    case serverError(String)
    case networkError(String)

    var errorDescription: String? {
        switch self {
        case .invalidURL:
            return "Invalid feedback server URL."
        case .emptyMessage:
            return "Please enter a brief description before sending."
        case .serverError(let message):
            return message
        case .networkError(let message):
            return "Could not reach CutClip servers: \(message)"
        }
    }
}

struct FeedbackPayload: Encodable {
    let message: String
    let email: String?
    let category: String
    let context: String
    let appVersion: String
    let osVersion: String
    let arch: String
    let deviceId: String
    let logs: String?
}

private struct FeedbackAPIResponse: Decodable {
    let success: Bool
    let message: String?
}

final class FeedbackService: Sendable {
    static let shared = FeedbackService()

    private let maxLogBytes = 75_000
    private let maxLogUTF16Units = 85_000
    private let maxLogLines = 400

    private init() {}

    func readSanitizedLogTail() -> String? {
        LoggingService.shared.flush()
        let logURL = LoggingService.shared.getLogFileURL()

        guard let rawContent = try? String(contentsOf: logURL, encoding: .utf8),
              !rawContent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
            return nil
        }

        let lines = rawContent.components(separatedBy: .newlines)
        let tailLines = lines.suffix(maxLogLines).joined(separator: "\n")

        var sanitized = sanitizeLogText(tailLines)
        sanitized = truncateTailSafely(sanitized, maxUTF8Bytes: maxLogBytes, maxUTF16Units: maxLogUTF16Units)
        return sanitized
    }

    private func sanitizeLogText(_ input: String) -> String {
        var result = input

        // Redact home directory username
        let homePath = FileManager.default.homeDirectoryForCurrentUser.path
        if !homePath.isEmpty {
            result = result.replacingOccurrences(of: homePath, with: "/Users/[REDACTED]")
        }

        // Redact full URLs (keeping only scheme + host so private video IDs & query tokens aren't leaked)
        if let urlRegex = try? NSRegularExpression(pattern: #"https?://([^/\s"'<>?#]+)[^\s"'<>)]*"#, options: [.caseInsensitive]) {
            let range = NSRange(result.startIndex..., in: result)
            result = urlRegex.stringByReplacingMatches(in: result, options: [], range: range, withTemplate: "https://$1/[REDACTED]")
        }

        // Redact license keys / bearer tokens / secrets
        if let secretRegex = try? NSRegularExpression(pattern: #"(Bearer\s+|license[_\s-]*key["':=\s]+|api[_\s-]*key["':=\s]+|token["':=\s]+)([A-Za-z0-9._-]{6,})"#, options: [.caseInsensitive]) {
            let range = NSRange(result.startIndex..., in: result)
            result = secretRegex.stringByReplacingMatches(in: result, options: [], range: range, withTemplate: "$1[REDACTED]")
        }

        return result
    }

    private func truncateTailSafely(_ text: String, maxUTF8Bytes: Int, maxUTF16Units: Int) -> String {
        if text.utf8.count <= maxUTF8Bytes && text.utf16.count <= maxUTF16Units {
            return text
        }

        // Walk backwards by Character so we never split a UTF-8 sequence or grapheme cluster
        var keptUTF8 = 0
        var keptUTF16 = 0
        var cutIndex = text.endIndex

        while cutIndex > text.startIndex {
            let prev = text.index(before: cutIndex)
            let ch = text[prev]
            let chUTF8 = ch.utf8.count
            let chUTF16 = ch.utf16.count
            if keptUTF8 + chUTF8 > maxUTF8Bytes || keptUTF16 + chUTF16 > maxUTF16Units {
                break
            }
            keptUTF8 += chUTF8
            keptUTF16 += chUTF16
            cutIndex = prev
        }

        return String(text[cutIndex...])
    }

    func sendFeedback(
        message: String,
        email: String?,
        category: FeedbackCategory,
        context: String,
        includeLogs: Bool
    ) async throws {
        let trimmedMessage = message.trimmingCharacters(in: .whitespacesAndNewlines)
        guard trimmedMessage.count >= 3 else {
            throw FeedbackError.emptyMessage
        }

        guard let url = URL(string: APIConfiguration.baseURL + APIConfiguration.Endpoints.feedback) else {
            throw FeedbackError.invalidURL
        }

        let version = Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String ?? "Unknown"
        let build = Bundle.main.infoDictionary?["CFBundleVersion"] as? String ?? ""
        let appVersion = build.isEmpty ? version : "\(version) (\(build))"
        let osVersion = ProcessInfo.processInfo.operatingSystemVersionString
        let arch = ProcessInfo.processInfo.machineHardwareName ?? "unknown"
        let deviceId = DeviceIdentifier.shared.getDeviceID()
        let trimmedEmail = email?.trimmingCharacters(in: .whitespacesAndNewlines)
        let logs = includeLogs ? readSanitizedLogTail() : nil

        let payload = FeedbackPayload(
            message: trimmedMessage,
            email: (trimmedEmail?.isEmpty == false) ? trimmedEmail : nil,
            category: category.rawValue,
            context: context,
            appVersion: appVersion,
            osVersion: osVersion,
            arch: arch,
            deviceId: deviceId,
            logs: logs
        )

        let bodyData = try JSONEncoder().encode(payload)
        var request = APIConfiguration.createRequest(url: url, method: "POST", body: bodyData)
        request.timeoutInterval = 20.0

        do {
            let (data, response) = try await URLSession.shared.data(for: request)
            guard let httpResponse = response as? HTTPURLResponse else {
                throw FeedbackError.serverError("Unexpected server response.")
            }

            let decoded = try? JSONDecoder().decode(FeedbackAPIResponse.self, from: data)
            if (200...299).contains(httpResponse.statusCode) && (decoded?.success ?? true) {
                LoggingService.shared.info("Feedback submitted successfully (category: \(category.rawValue), includeLogs: \(includeLogs))", category: "feedback")
                return
            }

            let errMsg = decoded?.message ?? "Server returned HTTP \(httpResponse.statusCode)."
            LoggingService.shared.error("Feedback submission rejected: \(errMsg)", category: "feedback")
            throw FeedbackError.serverError(errMsg)
        } catch let error as FeedbackError {
            throw error
        } catch {
            LoggingService.shared.error("Feedback submission network error: \(error.localizedDescription)", category: "feedback", error: error)
            throw FeedbackError.networkError(error.localizedDescription)
        }
    }
}
