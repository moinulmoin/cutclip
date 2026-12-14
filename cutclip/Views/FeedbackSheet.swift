//
//  FeedbackSheet.swift
//  cutclip
//
//  Modal sheet for reporting issues or sending feedback with optional diagnostic logs.
//

import SwiftUI

struct FeedbackSheet: View {
    @Environment(\.dismiss) private var dismiss

    let context: String
    @State private var category: FeedbackCategory
    @State private var message: String
    @State private var email: String = ""
    @State private var includeLogs: Bool = true
    @State private var showLogPreview: Bool = false
    @State private var previewedLogs: String = ""
    @State private var isSubmitting: Bool = false
    @State private var errorMessage: String?
    @State private var didSucceed: Bool = false

    init(
        defaultCategory: FeedbackCategory = .bug,
        context: String = "General",
        prefilledMessage: String = ""
    ) {
        self.context = context
        _category = State(initialValue: defaultCategory)
        _message = State(initialValue: prefilledMessage)
    }

    var body: some View {
        VStack(spacing: 0) {
            // Header
            HStack {
                Text("Send Feedback")
                    .font(CleanDS.Typography.title)
                    .foregroundColor(CleanDS.Colors.textPrimary)

                Spacer()

                Button("Close") {
                    dismiss()
                }
                .keyboardShortcut(.escape, modifiers: [])
            }
            .padding(CleanDS.Spacing.md)

            Divider()

            if didSucceed {
                VStack(spacing: CleanDS.Spacing.md) {
                    Spacer()
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 40))
                        .foregroundColor(CleanDS.Colors.success)

                    Text("Report Sent")
                        .font(CleanDS.Typography.headline)
                        .foregroundColor(CleanDS.Colors.textPrimary)

                    Text("Thanks for letting us know! We received your feedback and will look into it right away.")
                        .font(CleanDS.Typography.body)
                        .foregroundColor(CleanDS.Colors.textSecondary)
                        .multilineTextAlignment(.center)
                        .padding(.horizontal)

                    CleanActionButton("Done", style: .primary) {
                        dismiss()
                    }
                    .padding(.top, CleanDS.Spacing.sm)
                    Spacer()
                }
                .padding(CleanDS.Spacing.containerNormal)
            } else {
                VStack(alignment: .leading, spacing: CleanDS.Spacing.md) {
                    // Category picker
                    VStack(alignment: .leading, spacing: CleanDS.Spacing.xs) {
                        Text("Category")
                            .font(CleanDS.Typography.captionMedium)
                            .foregroundColor(CleanDS.Colors.textSecondary)

                        Picker("Category", selection: $category) {
                            ForEach(FeedbackCategory.allCases) { item in
                                Text(item.label).tag(item)
                            }
                        }
                        .pickerStyle(.segmented)
                        .labelsHidden()
                    }

                    // Description
                    VStack(alignment: .leading, spacing: CleanDS.Spacing.xs) {
                        Text("What happened?")
                            .font(CleanDS.Typography.captionMedium)
                            .foregroundColor(CleanDS.Colors.textSecondary)

                        TextEditor(text: $message)
                            .font(CleanDS.Typography.body)
                            .frame(minHeight: 110, maxHeight: 140)
                            .padding(6)
                            .background(Color(NSColor.textBackgroundColor))
                            .overlay(
                                RoundedRectangle(cornerRadius: CleanDS.Radius.small)
                                    .stroke(Color.gray.opacity(0.3), lineWidth: 1)
                            )
                            .disabled(isSubmitting)
                    }

                    // Optional Email
                    VStack(alignment: .leading, spacing: CleanDS.Spacing.xs) {
                        Text("Email (optional, so we can reply)")
                            .font(CleanDS.Typography.captionMedium)
                            .foregroundColor(CleanDS.Colors.textSecondary)

                        TextField("you@example.com", text: $email)
                            .textFieldStyle(.roundedBorder)
                            .disabled(isSubmitting)
                    }

                    // Include logs toggle + inspectable preview
                    VStack(alignment: .leading, spacing: CleanDS.Spacing.xs) {
                        Toggle(isOn: $includeLogs) {
                            VStack(alignment: .leading, spacing: 2) {
                                Text("Include diagnostic logs")
                                    .font(CleanDS.Typography.bodyMedium)
                                    .foregroundColor(CleanDS.Colors.textPrimary)
                                Text("Attaches recent redacted CutClip logs (URLs & paths stripped) and macOS version.")
                                    .font(CleanDS.Typography.caption)
                                    .foregroundColor(CleanDS.Colors.textSecondary)
                            }
                        }
                        .disabled(isSubmitting)

                        if includeLogs {
                            Button(action: {
                                if !showLogPreview {
                                    previewedLogs = FeedbackService.shared.readSanitizedLogTail() ?? "(No diagnostic logs found yet)"
                                }
                                showLogPreview.toggle()
                            }) {
                                HStack(spacing: 4) {
                                    Image(systemName: showLogPreview ? "chevron.down" : "chevron.right")
                                        .font(.caption2)
                                    Text(showLogPreview ? "Hide attached logs" : "Preview attached logs")
                                        .font(CleanDS.Typography.caption)
                                }
                                .foregroundColor(CleanDS.Colors.accent)
                            }
                            .buttonStyle(.plain)

                            if showLogPreview {
                                ScrollView {
                                    Text(previewedLogs)
                                        .font(.system(size: 10, design: .monospaced))
                                        .textSelection(.enabled)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                        .padding(6)
                                }
                                .frame(height: 90)
                                .background(Color(NSColor.textBackgroundColor))
                                .overlay(
                                    RoundedRectangle(cornerRadius: CleanDS.Radius.small)
                                        .stroke(Color.gray.opacity(0.25), lineWidth: 1)
                                )
                            }
                        }
                    }

                    if let errorMessage = errorMessage {
                        HStack(spacing: CleanDS.Spacing.xs) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .foregroundColor(CleanDS.Colors.error)
                            Text(errorMessage)
                                .font(CleanDS.Typography.caption)
                                .foregroundColor(CleanDS.Colors.error)
                        }
                    }

                    Spacer(minLength: 4)

                    HStack {
                        Spacer()

                        Button("Cancel") {
                            dismiss()
                        }
                        .disabled(isSubmitting)

                        CleanActionButton(
                            isSubmitting ? "Sending..." : "Send Feedback",
                            icon: isSubmitting ? "" : "paperplane.fill",
                            style: .primary,
                            isDisabled: message.trimmingCharacters(in: .whitespacesAndNewlines).count < 3 || isSubmitting
                        ) {
                            submit()
                        }
                    }
                }
                .padding(CleanDS.Spacing.md)
            }
        }
        .frame(width: 460, height: showLogPreview ? 520 : 440)
    }

    private func submit() {
        errorMessage = nil
        isSubmitting = true

        Task {
            do {
                try await FeedbackService.shared.sendFeedback(
                    message: message,
                    email: email,
                    category: category,
                    context: context,
                    includeLogs: includeLogs
                )
                await MainActor.run {
                    isSubmitting = false
                    didSucceed = true
                }
            } catch {
                await MainActor.run {
                    isSubmitting = false
                    errorMessage = error.localizedDescription
                }
            }
        }
    }
}
