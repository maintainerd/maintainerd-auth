import * as React from "react"

import { cn } from "@maintainerd/maintainerd-ui"
import { themeMode, themeVariables, type SavedTheme } from "@maintainerd/auth-platform/theme/theme"

type ThemeScopeProps = React.ComponentProps<"div"> & { theme: SavedTheme | null | undefined }

/**
 * A part of the page with another theme than the page: a preview, or a card per
 * theme. What is in it are the real components, so it looks as it will look.
 */
export function ThemeScope({ theme, className, style, ...props }: ThemeScopeProps) {
  const mode = themeMode(theme)
  const variables = themeVariables(theme)
  return (
    <div
      data-slot="theme-scope"
      className={cn(mode, "bg-background text-foreground", className)}
      style={{ ...variables, colorScheme: mode, fontFamily: variables["--md-font-family"], ...style } as React.CSSProperties}
      {...props}
    />
  )
}
