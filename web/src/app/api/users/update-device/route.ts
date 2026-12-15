import { polarApi } from "@/lib/polar";
import { prisma } from "@/lib/prisma";
import { NextRequest, NextResponse } from "next/server";
import { z } from "zod";

const updateDeviceSchema = z.object({
  deviceId: z.string().trim().min(4).max(128),
  license: z.string().trim().min(6).max(128),
});

export async function PUT(request: NextRequest) {
  try {
    const rawBody = await request.json().catch(() => null);
    const parsed = updateDeviceSchema.safeParse(rawBody);
    if (!parsed.success) {
      return NextResponse.json(
        { success: false, message: "Valid device ID and license key are required", data: null },
        { status: 400 }
      );
    }

    const { deviceId, license } = parsed.data;
    const organizationId = process.env.POLAR_ORGANIZATION_ID;
    if (!organizationId) {
      return NextResponse.json(
        { success: false, message: "License server misconfigured", data: null },
        { status: 503 }
      );
    }

    // 1. Always verify the license against Polar BEFORE mutating device ownership in DB.
    try {
      await polarApi.customerPortal.licenseKeys.validate({
        key: license,
        organizationId,
        conditions: {
          deviceId,
        },
      });
    } catch {
      return NextResponse.json(
        { success: false, message: "Invalid or revoked license key", data: null },
        { status: 403 }
      );
    }

    // 2. Find the target device
    const targetDevice = await prisma.device.findUnique({
      where: { deviceId },
      select: {
        id: true,
        deviceId: true,
        userId: true,
        user: {
          select: {
            license: true,
          },
        },
      },
    });

    if (!targetDevice) {
      return NextResponse.json(
        { success: false, message: "Device not found", data: null },
        { status: 404 }
      );
    }

    if (targetDevice.user?.license === license) {
      return NextResponse.json(
        { success: true, message: "License key already assigned to this device", data: null },
        { status: 200 }
      );
    }

    // 3. Prevent hijacking a license already bound to another device
    let user = await prisma.user.findFirst({
      where: { license },
      select: {
        id: true,
        license: true,
        device: {
          select: {
            deviceId: true,
          },
        },
      },
    });

    if (user?.device?.some((d) => d.deviceId !== deviceId)) {
      return NextResponse.json(
        { success: false, message: "License already used on another device", data: null },
        { status: 409 }
      );
    }

    if (!user) {
      const created = await prisma.user.create({
        data: { license },
        select: { id: true, license: true },
      });
      user = { ...created, device: [] };
    }

    const updatedDevice = await prisma.device.update({
      where: { deviceId },
      data: {
        userId: user.id,
      },
      select: {
        deviceId: true,
        user: {
          select: {
            id: true,
            license: true,
          },
        },
      },
    });

    return NextResponse.json({
      success: true,
      message: "Device updated successfully with license",
      data: {
        device: {
          deviceId: updatedDevice.deviceId,
          user: {
            id: updatedDevice.user!.id,
            license: updatedDevice.user!.license,
          },
        },
      },
    });
  } catch (error) {
    console.error("Error updating device license:", error);
    return NextResponse.json(
      { success: false, message: "Internal server error", data: null },
      { status: 500 }
    );
  }
}
