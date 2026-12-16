import { prisma } from '@/lib/prisma'
import { NextRequest, NextResponse } from 'next/server'

function maskLicense(license: string | null): string | null {
  if (!license) return null
  return license.length > 8 ? `${license.slice(0, 3)}…${license.slice(-4)}` : '••••'
}

export async function GET(request: NextRequest) {
  try {
    const { searchParams } = new URL(request.url)
    const deviceId = searchParams.get('deviceId')

    // Validate required parameter (v1 device IDs are 64-char SHA-256 hex; allow the create-device format)
    if (!deviceId || !/^[a-zA-Z0-9_-]{8,64}$/.test(deviceId)) {
      return NextResponse.json(
        { success: false, message: 'Valid device ID parameter is required', data: null },
        { status: 400 }
      )
    }

    // Check if device exists and include user data
    const device = await prisma.device.findUnique({
      where: { deviceId },
      select: {
        id: true,
        deviceId: true,
        freeCredits: true,
        user: {
          select: {
            id: true,
            email: true,
            name: true,
            license: true,
          }
        }
      }
    })

    if (device) {
      return NextResponse.json({
        success: true,
        message: 'Device found',
        data: {
          id: device.id,
          deviceId: device.deviceId,
          freeCredits: device.freeCredits,
          // Never return the full license key or PII: anyone holding a device ID could read them.
          // v1 clients only check that `license` is non-empty, so a masked key keeps them working.
          user: device.user ? {
            id: device.user.id,
            email: null,
            name: null,
            license: maskLicense(device.user.license),
          } : null
        },
      })
    } else {
      return NextResponse.json({
        success: false,
        message: 'Device not found',
        data: null
      })
    }

  } catch (error) {
    console.error('Error checking device ID:', error)
    return NextResponse.json(
      { success: false, message: 'Internal server error', data: null },
      { status: 500 }
    )
  }
}