'use client';

import { AppleIcon } from "@/components/ui/apple-icon";
import { Button } from "@/components/ui/button";
import Link from "next/link";

const product = {
  id: process.env.NEXT_PUBLIC_POLAR_PRODUCT_ID || "default-product-id",
  name: "Lifetime License (Personal Use)",
  price: 4.99
};


interface BuyButtonProps {
  size?: "sm" | "lg" | "default";
  className?: string;
}

export function BuyButton({ size = "lg", className }: BuyButtonProps) {
  return (
    <Link href={`/api/checkout?products=${product.id}`} passHref>
      <Button size={size} className={className}>
        <AppleIcon />
        Buy Pro - ${product.price}
      </Button>
    </Link>
  );
}