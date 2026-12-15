import { prisma } from "@/lib/prisma";
import { NextRequest, NextResponse } from "next/server";

// Validate deviceId format (alphanumeric, hyphens, underscores, 8-64 chars)
function isValidDeviceId(deviceId: string): boolean {
  const deviceIdRegex = /^[a-zA-Z0-9_-]{8,64}$/;
  return deviceIdRegex.test(deviceId);
}

export async function POST(request: NextRequest) {
  try {
    const { deviceId } = await request.json();

    // Validate required fields
    if (!deviceId) {
      return NextResponse.json(
        { success: false, message: "Device ID is required", data: null },
        { status: 400 }
      );
    }

    // Validate deviceId format
    if (!isValidDeviceId(deviceId)) {
      return NextResponse.json(
        { success: false, message: "Invalid device ID format. Must be 8-64 characters, alphanumeric with hyphens or underscores", data: null },
        { status: 400 }
      );
    }

    // Use upsert to handle duplicates gracefully
    const device = await prisma.device.upsert({
      where: { deviceId },
      create: {
        deviceId,
        freeCredits: 5
      },
      update: {}, // Don't update anything if device exists
      select: {
        id: true,
        deviceId: true,
        freeCredits: true,
        createdAt: true
      }
    });

    return NextResponse.json({
      success: true,
      message: "Device initialized successfully",
      data: device
    });

  } catch (error) {
    console.error("Error creating device:", error);
    return NextResponse.json(
      { success: false, message: "Internal server error", data: null },
      { status: 500 }
    );
  }
}
