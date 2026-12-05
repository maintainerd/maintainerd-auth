import type { CSSProperties } from "react"
import { hexToRgba } from "../themeTokens"

// Inline-style helpers the branding previews share (split out of BrandingForm, UIX-016).

// The console's product name, shown when a theme sets no logo label: a value, not copy.
export const DEFAULT_CONSOLE_LOGO_LABEL = "Maintainerd-Auth"

export type TopPanelPreviewBranding = {
  logoLabel: string
  logoDetail?: string
  showLogoLabel: boolean
  logoUrl?: string | null
}

export function inputControlStyle(style: CSSProperties): CSSProperties {
  return {
    ...style,
    minHeight: "2.5rem",
  }
}

export function joinedPhoneSegmentStyle(style: CSSProperties, side: "left" | "right"): CSSProperties {
  const radius = style.borderRadius
  const joinedStyle: CSSProperties = {
    ...inputControlStyle(style),
    borderRadius: 0,
  }

  if (side === "left") {
    return {
      ...joinedStyle,
      borderRightWidth: 0,
      borderTopLeftRadius: radius,
      borderBottomLeftRadius: radius,
      borderTopRightRadius: 0,
      borderBottomRightRadius: 0,
    }
  }

  return {
    ...joinedStyle,
    borderTopLeftRadius: 0,
    borderBottomLeftRadius: 0,
    borderTopRightRadius: radius,
    borderBottomRightRadius: radius,
  }
}

export function tokensFallback(value: CSSProperties["backgroundColor"], fallback: string) {
  return typeof value === "string" && value && value !== "transparent" ? value : fallback
}

export function withAlpha(hex: string | undefined, alpha: number) {
  return hexToRgba(hex, alpha)
}

export function styleForComponent(tokens: Record<string, string>, component: string): CSSProperties {
  return {
    backgroundColor: componentValue(tokens, component, "background"),
    borderColor: componentValue(tokens, component, "borderColor"),
    borderStyle: "solid",
    borderWidth: componentValue(tokens, component, "borderThickness"),
    borderRadius: componentValue(tokens, component, "borderRadius"),
    color: componentValue(tokens, component, "textColor"),
    ...sizeStyle(componentValue(tokens, component, "size")),
  }
}

export function componentValue(tokens: Record<string, string>, component: string, key: string) {
  return tokens[`components.${component}.${key}`]
}

function sizeStyle(size: string | undefined): CSSProperties {
  if (size === "sm") return { fontSize: "0.75rem", minHeight: "1.75rem" }
  if (size === "lg") return { fontSize: "1rem", minHeight: "2.75rem" }
  return { fontSize: "0.875rem", minHeight: "2.25rem" }
}

export function badgeSizeStyle(size: string | undefined): CSSProperties {
  if (size === "md") return { fontSize: "0.875rem", padding: "0.1875rem 0.625rem" }
  if (size === "lg") return { fontSize: "1rem", padding: "0.25rem 0.75rem" }
  return { fontSize: "0.75rem", padding: "0.125rem 0.5rem" }
}

/** The uploaded logo as a data URL, or null before a file is chosen. */
export function uploadedLogoUrl(data: string, contentType: string): string | null {
  return data ? `data:${contentType};base64,${data}` : null
}
