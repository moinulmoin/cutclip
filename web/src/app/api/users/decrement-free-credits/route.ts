import { prisma } from "@/lib/prisma";
import { NextRequest, NextResponse } from "next/server";

// only when user license is not found, use free credits
export async function PUT(request: NextRequest) {
  try {
    const { deviceId } = await request.json();

    // Validate required fields
    if (typeof deviceId !== "string" || !/^[a-zA-Z0-9_-]{8,64}$/.test(deviceId)) {
      return NextResponse.json(
        { success: false, message: "Valid device ID is required" },
        { status: 400 }
      );
    }

    // Atomic conditional decrement: concurrent requests can't drive credits below zero
    const { count } = await prisma.device.updateMany({
      where: { deviceId, freeCredits: { gt: 0 } },
      data: { freeCredits: { decrement: 1 } },
    });

    if (count === 0) {
      const existingDevice = await prisma.device.findUnique({
        where: { deviceId },
        select: { freeCredits: true },
      });
      if (!existingDevice) {
        return NextResponse.json(
          { success: false, message: "Device not found" },
          { status: 404 }
        );
      }
      return NextResponse.json(
        {
          success: false,
          message: "Insufficient free credits",
          data: {
            freeCredits: existingDevice.freeCredits,
          }
        },
        { status: 400 }
      );
    }

    const updatedDevice = await prisma.device.findUniqueOrThrow({
      where: { deviceId },
      select: {
        id: true,
        deviceId: true,
        freeCredits: true,
      }
    });

    return NextResponse.json({
      success: true,
      message: `1 credit decremented successfully`,
      data: {
        device: {
          id: updatedDevice.id,
          deviceId: updatedDevice.deviceId,
          freeCredits: updatedDevice.freeCredits,
        },
      }
    });

  } catch (error) {
    console.error("Error decrementing credits:", error);
    return NextResponse.json(
      { success: false, message: "Internal server error" },
      { status: 500 }
    );
  }
}