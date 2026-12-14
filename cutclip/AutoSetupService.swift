//
//  AutoSetupService.swift
//  cutclip
//
//  Created by Moinul Moin on 6/21/25.
//

import Foundation

@MainActor
class AutoSetupService: ObservableObject, Sendable {
    @Published var setupProgress: Double = 0.0
    @Published var setupMessage: String = "Preparing..."
    @Published var isSetupComplete: Bool = false
    @Published var setupError: String?

    private let binDirectory: URL
    private let processExecutor = ProcessExecutor()

    init() {
        let appSupport = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first!
        binDirectory = appSupport.appendingPathComponent("CutClip/bin")

        // Create bin directory if it doesn't exist
        try? FileManager.default.createDirectory(at: binDirectory, withIntermediateDirectories: true)
    }

    nonisolated func performAutoSetup() async {
        await MainActor.run {
            self.setupProgress = 0.0
            self.setupError = nil
            self.isSetupComplete = false
        }

        do {
            // Step 1: Download yt-dlp
            await updateProgress(0.1, "Downloading required tools (1/3)...")
            try await downloadYtDlp()

            // Step 2: Download FFmpeg
            await updateProgress(0.4, "Downloading video engine (2/3)...")
            try await downloadFFmpeg()

            // Step 3: Download Deno (JS runtime for YouTube extraction)
            await updateProgress(0.7, "Downloading runtime component (3/3)...")
            try await downloadDeno()

            // Step 4: Make executable
            await updateProgress(0.85, "Configuring tools...")
            try makeExecutable()

            // Step 5: Verify
            await updateProgress(0.92, "Finalizing setup...")
            try await verifyBinaries()

            // Complete
            await updateProgress(1.0, "Setup complete! 🎉")
            await MainActor.run {
                self.isSetupComplete = true
            }

        } catch {
            // Remove deno marker binary on incomplete/unverified setup so BinaryManager
            // will not treat a partial installation as configured on next launch.
            let denoURL = binDirectory.appendingPathComponent("deno")
            try? FileManager.default.removeItem(at: denoURL)

            await MainActor.run {
                // Provide specific error messages based on failure type
                if let setupError = error as? SetupError {
                    switch setupError {
                    case .downloadFailed(let message):
                        if message.contains("network") || message.contains("connection") {
                            self.setupError = "No internet connection. Please check your connection and try again."
                        } else if message.contains("space") || message.contains("disk") {
                            self.setupError = "Insufficient disk space. Please free up space and try again."
                        } else {
                            self.setupError = "Download failed (\(message)). Please try again or send us a report."
                        }
                    case .extractionFailed(_):
                        self.setupError = "Failed to extract downloaded files. Please try again or check disk space."
                    case .verificationFailed(let message):
                        self.setupError = "Setup verification failed: \(message). The downloaded tools may be corrupted."
                    case .permissionError(_):
                        self.setupError = "Permission denied. Please run the app with appropriate permissions."
                    }
                } else if error is URLError {
                    self.setupError = "No internet connection. Please check your connection and try again."
                } else if error.localizedDescription.contains("space") || error.localizedDescription.contains("disk") {
                    self.setupError = "Insufficient disk space. Please free up space and try again."
                } else if error.localizedDescription.contains("network") || error.localizedDescription.contains("connection") {
                    self.setupError = "Network error. Please check your connection and try again."
                } else {
                    self.setupError = "Setup failed: \(error.localizedDescription). Please try again."
                }

                print("❌ Setup failed with error: \(error)")
            }
        }
    }

    nonisolated private var isAppleSilicon: Bool {
        let arch = ProcessInfo.processInfo.machineHardwareName?.lowercased() ?? ""
        return arch.contains("arm64") || arch.contains("aarch64")
    }

    nonisolated private func downloadYtDlp() async throws {
        // Use the universal macOS binary which is more compatible
        let ytDlpURL = URL(string: "https://github.com/yt-dlp/yt-dlp/releases/latest/download/yt-dlp_macos")!
        let destinationURL = binDirectory.appendingPathComponent("yt-dlp")

        // Retry logic with exponential backoff for large binary downloads
        var lastError: Error?
        for attempt in 1...3 {
            do {
                let (tempURL, response) = try await URLSession.shared.download(from: ytDlpURL)

                if let httpResponse = response as? HTTPURLResponse, httpResponse.statusCode != 200 {
                    throw SetupError.downloadFailed("yt-dlp HTTP \(httpResponse.statusCode)")
                }

                // Remove existing file if it exists
                if FileManager.default.fileExists(atPath: destinationURL.path) {
                    try FileManager.default.removeItem(at: destinationURL)
                }

                try FileManager.default.moveItem(at: tempURL, to: destinationURL)

                // Make executable immediately after download
                try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: destinationURL.path)

                // Remove quarantine attribute from yt-dlp binary
                removeQuarantine(from: destinationURL.path)
                if attempt > 1 {
                    LoggingService.shared.info("yt-dlp download succeeded on attempt \(attempt)", category: "setup")
                }
                return
            } catch {
                lastError = error
                LoggingService.shared.error("yt-dlp download failed on attempt \(attempt)/3: \(error.localizedDescription)", category: "setup", error: error)

                if attempt < 3 {
                    let delay = min(2.0 * Double(attempt), 5.0)
                    try await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
                }
            }
        }

        LoggingService.shared.error("yt-dlp download failed after 3 attempts", category: "setup")
        throw lastError ?? SetupError.downloadFailed("Failed to download yt-dlp")
    }

    nonisolated private func downloadFFmpeg() async throws {
        // Use architecture-specific static FFmpeg 9+ build from martin-riedl.de
        let archPath = isAppleSilicon ? "arm64" : "amd64"
        let ffmpegURL = URL(string: "https://ffmpeg.martin-riedl.de/redirect/latest/macos/\(archPath)/release/ffmpeg.zip")!
        LoggingService.shared.info("Downloading FFmpeg (\(archPath)) from \(ffmpegURL.absoluteString)", category: "setup")

        let destinationURL = binDirectory.appendingPathComponent("ffmpeg.zip")

        // Retry logic with exponential backoff for large binary downloads
        var lastError: Error?
        var succeeded = false
        for attempt in 1...3 {
            do {
                let session = URLSession.shared
                let (tempURL, response) = try await session.download(from: ffmpegURL)

                if let httpResponse = response as? HTTPURLResponse {
                    LoggingService.shared.info("FFmpeg download HTTP status: \(httpResponse.statusCode)", category: "setup")
                    if httpResponse.statusCode != 200 {
                        throw SetupError.downloadFailed("FFmpeg HTTP \(httpResponse.statusCode)")
                    }
                }

                if FileManager.default.fileExists(atPath: destinationURL.path) {
                    try FileManager.default.removeItem(at: destinationURL)
                }

                try FileManager.default.moveItem(at: tempURL, to: destinationURL)
                if attempt > 1 {
                    LoggingService.shared.info("FFmpeg download succeeded on attempt \(attempt)", category: "setup")
                }
                lastError = nil
                succeeded = true
                break
            } catch {
                lastError = error
                LoggingService.shared.error("FFmpeg download failed on attempt \(attempt)/3: \(error.localizedDescription)", category: "setup", error: error)

                if attempt < 3 {
                    let delay = min(2.0 * Double(attempt), 5.0)
                    try await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
                }
            }
        }

        if !succeeded {
            LoggingService.shared.error("FFmpeg download failed after 3 attempts", category: "setup")
            throw lastError ?? SetupError.downloadFailed("Failed to download FFmpeg")
        }

        // Extract the zip
        try await extractBinary(
            zipName: "ffmpeg.zip",
            tempDirName: "ffmpeg_temp",
            binaryName: "ffmpeg"
        )
    }

    nonisolated private func downloadDeno() async throws {
        // Deno is required by yt-dlp to solve YouTube JS challenges (EJS)
        let denoAsset = isAppleSilicon ? "deno-aarch64-apple-darwin.zip" : "deno-x86_64-apple-darwin.zip"
        let denoURL = URL(string: "https://github.com/denoland/deno/releases/latest/download/\(denoAsset)")!
        LoggingService.shared.info("Downloading Deno (\(denoAsset))", category: "setup")

        let destinationURL = binDirectory.appendingPathComponent("deno.zip")

        var lastError: Error?
        var succeeded = false
        for attempt in 1...3 {
            do {
                let (tempURL, response) = try await URLSession.shared.download(from: denoURL)

                if let httpResponse = response as? HTTPURLResponse {
                    LoggingService.shared.info("Deno download HTTP status: \(httpResponse.statusCode)", category: "setup")
                    if httpResponse.statusCode != 200 {
                        throw SetupError.downloadFailed("Deno HTTP \(httpResponse.statusCode)")
                    }
                }

                if FileManager.default.fileExists(atPath: destinationURL.path) {
                    try FileManager.default.removeItem(at: destinationURL)
                }

                try FileManager.default.moveItem(at: tempURL, to: destinationURL)
                lastError = nil
                succeeded = true
                break
            } catch {
                lastError = error
                LoggingService.shared.error("Deno download failed on attempt \(attempt)/3: \(error.localizedDescription)", category: "setup", error: error)

                if attempt < 3 {
                    let delay = min(2.0 * Double(attempt), 5.0)
                    try await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
                }
            }
        }

        if !succeeded {
            LoggingService.shared.error("Deno download failed after 3 attempts", category: "setup")
            throw lastError ?? SetupError.downloadFailed("Failed to download Deno")
        }

        try await extractBinary(
            zipName: "deno.zip",
            tempDirName: "deno_temp",
            binaryName: "deno"
        )
    }

    nonisolated private func extractBinary(zipName: String, tempDirName: String, binaryName: String) async throws {
        let zipURL = binDirectory.appendingPathComponent(zipName)
        let tempExtractDir = binDirectory.appendingPathComponent(tempDirName)

        try? FileManager.default.removeItem(at: tempExtractDir)
        try FileManager.default.createDirectory(at: tempExtractDir, withIntermediateDirectories: true)

        let config = ProcessConfiguration(
            executablePath: "/usr/bin/unzip",
            arguments: ["-o", zipURL.path, "-d", tempExtractDir.path],
            timeout: 60
        )

        let success = try await processExecutor.executeSimple(config)
        if !success {
            throw SetupError.extractionFailed("Failed to extract \(binaryName)")
        }

        // Locate binary at root or nested subdirectory
        let destinationBinary = binDirectory.appendingPathComponent(binaryName)
        guard let foundBinary = findExtractedBinary(named: binaryName, in: tempExtractDir) else {
            throw SetupError.extractionFailed("\(binaryName) binary not found in archive")
        }

        try? FileManager.default.removeItem(at: destinationBinary)
        try FileManager.default.moveItem(at: foundBinary, to: destinationBinary)

        removeQuarantine(from: destinationBinary.path)

        // Clean up archive and temp folder
        try? FileManager.default.removeItem(at: zipURL)
        try? FileManager.default.removeItem(at: tempExtractDir)
    }

    nonisolated private func findExtractedBinary(named binaryName: String, in directory: URL) -> URL? {
        let directPath = directory.appendingPathComponent(binaryName)
        if FileManager.default.fileExists(atPath: directPath.path) {
            return directPath
        }
        if let enumerator = FileManager.default.enumerator(at: directory, includingPropertiesForKeys: [.isRegularFileKey]) {
            for case let fileURL as URL in enumerator {
                if fileURL.lastPathComponent == binaryName {
                    return fileURL
                }
            }
        }
        return nil
    }

    nonisolated private func makeExecutable() throws {
        let ytDlpPath = binDirectory.appendingPathComponent("yt-dlp").path
        let ffmpegPath = binDirectory.appendingPathComponent("ffmpeg").path
        let denoPath = binDirectory.appendingPathComponent("deno").path

        // Make files executable
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: ytDlpPath)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: ffmpegPath)
        if FileManager.default.fileExists(atPath: denoPath) {
            try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: denoPath)
        }

        // Remove quarantine attributes first
        removeQuarantine(from: ytDlpPath)
        removeQuarantine(from: ffmpegPath)
        if FileManager.default.fileExists(atPath: denoPath) {
            removeQuarantine(from: denoPath)
        }

        // Ensure valid code signatures (preserve upstream valid signatures, ad-hoc sign if unsigned/invalid)
        ensureValidSignature(at: ytDlpPath)
        ensureValidSignature(at: ffmpegPath)
        if FileManager.default.fileExists(atPath: denoPath) {
            ensureValidSignature(at: denoPath)
        }
    }

    nonisolated private func ensureValidSignature(at path: String) {
        let fileName = URL(fileURLWithPath: path).lastPathComponent
        let verify = Process()
        verify.executableURL = URL(fileURLWithPath: "/usr/bin/codesign")
        verify.arguments = ["-v", path]
        verify.standardOutput = FileHandle.nullDevice
        verify.standardError = FileHandle.nullDevice

        do {
            try verify.run()
            verify.waitUntilExit()
            if verify.terminationStatus == 0 {
                LoggingService.shared.info("\(fileName) already has a valid signature", category: "setup")
                return
            }
        } catch {
            LoggingService.shared.debug("Signature verify check failed for \(fileName): \(error)", category: "setup")
        }

        signBinaryAdHoc(at: path)
    }
    
    nonisolated private func removeQuarantine(from path: String) {
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/xattr")
        process.arguments = ["-d", "com.apple.quarantine", path]
        
        do {
            try process.run()
            process.waitUntilExit()
            
            if process.terminationStatus == 0 {
                LoggingService.shared.info("Removed quarantine from \(URL(fileURLWithPath: path).lastPathComponent)", category: "setup")
            }
        } catch {
            // It's OK if this fails - the attribute might not exist
            LoggingService.shared.debug("No quarantine to remove from \(URL(fileURLWithPath: path).lastPathComponent)", category: "setup")
        }
    }
    
    nonisolated private func signBinaryAdHoc(at path: String) {
        let fileName = URL(fileURLWithPath: path).lastPathComponent
        
        // First remove existing signature completely
        let removeSignature = Process()
        removeSignature.executableURL = URL(fileURLWithPath: "/usr/bin/codesign")
        removeSignature.arguments = ["--remove-signature", path]
        
        do {
            try removeSignature.run()
            removeSignature.waitUntilExit()
            LoggingService.shared.debug("Removed existing signature from \(fileName)", category: "setup")
        } catch {
            LoggingService.shared.debug("No existing signature to remove from \(fileName)", category: "setup")
        }
        
        // For PyInstaller binaries like yt-dlp, use less restrictive signing
        let isYtDlp = fileName == "yt-dlp"
        
        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/codesign")
        
        if isYtDlp {
            // For yt-dlp, don't use hardened runtime as it interferes with PyInstaller's extraction
            process.arguments = [
                "--force",
                "--sign", "-",
                "--timestamp=none",
                path
            ]
        } else {
            // For regular binaries like ffmpeg, use hardened runtime
            process.arguments = [
                "--force",
                "--sign", "-",
                "--timestamp=none",
                "--options", "runtime",
                path
            ]
        }
        
        do {
            try process.run()
            process.waitUntilExit()
            
            if process.terminationStatus == 0 {
                LoggingService.shared.info("Successfully signed \(fileName) with ad-hoc signature", category: "setup")
            } else {
                LoggingService.shared.error("Failed to sign \(fileName), exit code: \(process.terminationStatus)", category: "setup")
            }
        } catch {
            LoggingService.shared.error("Error signing \(fileName): \(error)", category: "setup")
        }
    }

    nonisolated private func verifyBinaries() async throws {
        let ytDlpPath = binDirectory.appendingPathComponent("yt-dlp").path
        let ffmpegPath = binDirectory.appendingPathComponent("ffmpeg").path
        
        LoggingService.shared.info("Verifying binaries - yt-dlp: \(ytDlpPath), ffmpeg: \(ffmpegPath)", category: "setup")

        // Test yt-dlp with retry logic
        var ytDlpWorking = false
        for attempt in 1...3 {
            ytDlpWorking = await testBinary(path: ytDlpPath, args: ["--help"])
            if ytDlpWorking {
                break
            }
            if attempt < 3 {
                LoggingService.shared.warning("yt-dlp verification attempt \(attempt) failed, retrying...", category: "setup")
                try await Task.sleep(nanoseconds: 500_000_000) // 0.5 seconds
            }
        }
        
        guard ytDlpWorking else {
            LoggingService.shared.error("yt-dlp verification failed after 3 attempts. The downloaded tools may be corrupted.", category: "setup")
            throw SetupError.verificationFailed("yt-dlp verification failed after 3 attempts. The downloaded tools may be corrupted.")
        }

        // Test ffmpeg with retry logic
        var ffmpegWorking = false
        for attempt in 1...3 {
            ffmpegWorking = await testBinary(path: ffmpegPath, args: ["-version"])
            if ffmpegWorking {
                break
            }
            if attempt < 3 {
                print("⚠️ FFmpeg verification attempt \(attempt) failed, retrying...")
                try await Task.sleep(nanoseconds: 500_000_000) // 0.5 seconds
            }
        }
        
        guard ffmpegWorking else {
            throw SetupError.verificationFailed("FFmpeg verification failed after 3 attempts")
        }

        // Test deno with retry logic
        let denoPath = binDirectory.appendingPathComponent("deno").path
        var denoWorking = false
        for attempt in 1...3 {
            denoWorking = await testBinary(path: denoPath, args: ["--version"])
            if denoWorking {
                break
            }
            if attempt < 3 {
                LoggingService.shared.warning("Deno verification attempt \(attempt) failed, retrying...", category: "setup")
                try await Task.sleep(nanoseconds: 500_000_000)
            }
        }

        guard denoWorking else {
            throw SetupError.verificationFailed("Deno runtime verification failed after 3 attempts")
        }
    }

    nonisolated private func testBinary(path: String, args: [String]) async -> Bool {
        // Check if file exists first
        guard FileManager.default.fileExists(atPath: path) else {
            LoggingService.shared.error("Binary not found at path: \(path)", category: "setup")
            return false
        }
        
        // Check if file is executable
        do {
            let attributes = try FileManager.default.attributesOfItem(atPath: path)
            if let permissions = attributes[.posixPermissions] as? NSNumber {
                LoggingService.shared.debug("Binary permissions for \(URL(fileURLWithPath: path).lastPathComponent): \(String(format: "%o", permissions.intValue))", category: "setup")
            }
        } catch {
            LoggingService.shared.error("Failed to get binary attributes: \(error)", category: "setup")
        }
        
        // Use full path execution - no need for PATH since we're using absolute paths
        let config = ProcessConfiguration(
            executablePath: path,
            arguments: args,
            environment: [
                "PATH": "/usr/bin:/bin",
                "HOME": NSTemporaryDirectory()
            ],
            timeout: 10 // 10 seconds for binary test
        )

        do {
            let result = try await processExecutor.execute(config)
            LoggingService.shared.debug("Binary test result for \(URL(fileURLWithPath: path).lastPathComponent) - Exit code: \(result.exitCode)", category: "setup")
            if let output = result.outputString, !output.isEmpty {
                LoggingService.shared.debug("Output: \(output.prefix(200))...", category: "setup")
            }
            if let error = result.errorString, !error.isEmpty {
                LoggingService.shared.debug("Error: \(error.prefix(200))...", category: "setup")
            }
            
            // Be more lenient with exit codes
            // Some binaries return non-zero for --help or --version
            if result.exitCode == 0 {
                return true
            }
            
            // Check if we got expected output even with non-zero exit code
            let output = (result.outputString ?? "") + (result.errorString ?? "")
            let lowercaseOutput = output.lowercased()
            
            // For yt-dlp --help, check if we got help text
            if args.contains("--help") && (lowercaseOutput.contains("usage:") || lowercaseOutput.contains("options:")) {
                LoggingService.shared.info("Binary produced help output despite exit code \(result.exitCode)", category: "setup")
                return true
            }
            
            // For ffmpeg -version or deno --version, check if we got version info
            if (args.contains("-version") || args.contains("--version")) && (lowercaseOutput.contains("ffmpeg") || lowercaseOutput.contains("deno") || lowercaseOutput.contains("version")) {
                print("✅ Binary produced version output despite exit code \(result.exitCode)")
                return true
            }
            
            return false
        } catch {
            print("❌ Binary test failed with error: \(error)")
            return false
        }
    }

    nonisolated private func updateProgress(_ progress: Double, _ message: String) async {
        await MainActor.run {
            self.setupProgress = progress
            self.setupMessage = message
        }

        // Small delay for visual feedback
        try? await Task.sleep(nanoseconds: 500_000_000) // 0.5 seconds
    }

    // Public method to get binary paths after setup
    nonisolated func getBinaryPaths() -> (ytDlp: String?, ffmpeg: String?, deno: String?) {
        let ytDlpPath = binDirectory.appendingPathComponent("yt-dlp").path
        let ffmpegPath = binDirectory.appendingPathComponent("ffmpeg").path
        let denoPath = binDirectory.appendingPathComponent("deno").path

        let ytDlpExists = FileManager.default.fileExists(atPath: ytDlpPath)
        let ffmpegExists = FileManager.default.fileExists(atPath: ffmpegPath)
        let denoExists = FileManager.default.fileExists(atPath: denoPath)

        return (
            ytDlp: ytDlpExists ? ytDlpPath : nil,
            ffmpeg: ffmpegExists ? ffmpegPath : nil,
            deno: denoExists ? denoPath : nil
        )
    }
}

enum SetupError: LocalizedError, Sendable {
    case downloadFailed(String)
    case extractionFailed(String)
    case verificationFailed(String)
    case permissionError(String)

    var errorDescription: String? {
        switch self {
        case .downloadFailed(let message):
            return "Download failed: \(message)"
        case .extractionFailed(let message):
            return "Extraction failed: \(message)"
        case .verificationFailed(let message):
            return "Verification failed: \(message)"
        case .permissionError(let message):
            return "Permission error: \(message)"
        }
    }
}

extension ProcessInfo {
    var machineHardwareName: String? {
        var size = 0
        sysctlbyname("hw.machine", nil, &size, nil, 0)
        var machine = [CChar](repeating: 0, count: size)
        sysctlbyname("hw.machine", &machine, &size, nil, 0)
        // Remove null terminator and convert to String
        let machineString = machine.withUnsafeBufferPointer { buffer in
            let data = Data(buffer: buffer)
            return String(data: data, encoding: .utf8)?
                .trimmingCharacters(in: .controlCharacters)
                .trimmingCharacters(in: CharacterSet(charactersIn: "\0"))
        }
        return machineString
    }
}