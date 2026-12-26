import Link from "next/link";
import type { AnchorHTMLAttributes, ComponentProps, ReactNode } from "react";
import { Pile } from "@/components/seasonal/Cover";
import { Spinner } from "./feedback";

type Variant = "primary" | "secondary" | "ghost" | "danger";
type Size = "md" | "sm";

const variantClass: Record<Variant, string> = {
  primary: "bg-accent text-accent-on font-semibold hover:bg-accent-hover",
  secondary: "bg-surface-sunken text-ink font-medium hover:bg-hover",
  ghost: "bg-transparent text-ink-2 font-medium hover:bg-hover hover:text-ink",
  danger: "bg-danger-bg text-danger font-semibold hover:brightness-95",
};

const sizeClass: Record<Size, string> = {
  md: "h-ctl px-3.5 text-[14px]",
  sm: "h-ctl-sm px-2.5 text-[13px]",
};

const base =
  "relative inline-flex shrink-0 items-center justify-center gap-1.5 whitespace-nowrap rounded-md transition-colors disabled:cursor-not-allowed disabled:bg-surface-sunken disabled:text-ink-disabled";

export function Button({
  variant = "secondary",
  size = "md",
  className = "",
  loading = false,
  disabled,
  children,
  ...rest
}: ComponentProps<"button"> & {
  variant?: Variant;
  size?: Size;
  loading?: boolean;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={`${base} ${variantClass[variant]} ${sizeClass[size]} ${className}`}
      {...rest}
    >
      {loading && <Spinner size={13} />}
      {children}
      {variant === "primary" && <Pile size="xs" />}
    </button>
  );
}

export function LinkButton({
  href,
  variant = "secondary",
  size = "md",
  className = "",
  children,
  ...rest
}: Omit<AnchorHTMLAttributes<HTMLAnchorElement>, "href"> & {
  href: string;
  variant?: Variant;
  size?: Size;
  children: ReactNode;
}) {
  return (
    <Link href={href} className={`${base} ${variantClass[variant]} ${sizeClass[size]} ${className}`} {...rest}>
      {children}
      {variant === "primary" && <Pile size="xs" />}
    </Link>
  );
}

export function IconButton({
  label,
  variant = "secondary",
  size = "md",
  className = "",
  children,
  ...rest
}: ComponentProps<"button"> & {
  label: string;
  variant?: Variant;
  size?: Size;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className={`inline-flex shrink-0 items-center justify-center rounded-md transition-colors disabled:cursor-not-allowed disabled:opacity-50 ${
        variant === "secondary" ? "text-ink-2" : ""
      } ${variantClass[variant]} ${size === "md" ? "size-ctl" : "size-ctl-sm"} ${className}`}
      {...rest}
    >
      {children}
    </button>
  );
}
