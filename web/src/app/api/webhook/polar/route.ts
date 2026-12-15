import { prisma } from "@/lib/prisma";
import { Webhooks } from "@polar-sh/nextjs";

export const POST = Webhooks({
	webhookSecret: process.env.POLAR_WEBHOOK_SECRET!,
	onPayload: async (payload) => {
		if (payload.type !== "checkout.updated") {
			return;
		}
		const { id, status, customerName, customerEmail, product } = payload.data;
		if (status !== "succeeded") {
			return;
		}
		const benefitId = product?.benefits?.[0]?.id;
		if (!benefitId || !customerEmail) {
			console.warn(`Polar checkout ${id} succeeded without benefit/email; skipping DB sync`);
			return;
		}

		// Idempotent record creation keyed by email so webhook retries never create duplicates.
		const existing = await prisma.user.findFirst({
			where: { email: customerEmail },
			select: { id: true },
		});
		if (!existing) {
			await prisma.user.create({
				data: {
					name: customerName,
					email: customerEmail,
					license: benefitId,
				},
			});
		}
	},
});
