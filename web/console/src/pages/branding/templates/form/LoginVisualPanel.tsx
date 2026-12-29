import { LayeredShield, cn } from "@maintainerd/maintainerd-ui"
import { useTranslation } from "react-i18next"
import { resolveBrandingLogoUrl } from "@/utils/branding"
import type { AuthUiTemplatePresentation, AuthUiTemplate, SplitShowcaseVisualStyle } from "@/lib/branding/authUiTemplates"

/** What the previews show of a theme's brand. */
export type PreviewBrand = {
  logoLabel: string
  logoDetail?: string
  showLogoLabel: boolean
  logoUrl?: string | null
  /** For the dark top bar and the picture; the logo itself when there is none. */
  logoDarkUrl?: string | null
}

/** A colour of the theme, let through a little. */
const withAlpha = (color: string, alpha: number) => `color-mix(in srgb, ${color} ${Math.round(alpha * 100)}%, transparent)`

export function LoginVisualPanel({
  branding,
  template,
  tokens,
  presentation,
}: {
  branding: PreviewBrand
  template: AuthUiTemplate
  tokens: Record<string, string>
  presentation: AuthUiTemplatePresentation
}) {
  const visualStyle = presentation.splitShowcaseVisualStyle
  const { t } = useTranslation()
  const usesSplitArtwork =
    template.previewVariant === "split-showcase" ||
    template.previewVariant === "stepper-flow" ||
    template.previewVariant === "editorial-cover"
  const showVisualBrand = template.previewVariant === "split-showcase"
  // The layered shield is the Maintainerd logo: a tenant with its own never gets it.
  const artwork = !usesSplitArtwork || (visualStyle === "layered-shield" && branding.logoUrl) ? "default" : visualStyle
  const panelTitle = usesSplitArtwork ? presentation.splitShowcaseTitle : template.label
  const panelSubtitle = usesSplitArtwork ? presentation.splitShowcaseSubtitle : template.flowTreatment

  return (
    <div className="relative flex h-full min-h-[280px] flex-col justify-between overflow-hidden p-8" style={{ backgroundColor: tokens["colors.authVisualPanelBackground"], color: tokens["colors.authVisualPanelText"] }}>
      <SplitShowcaseVisualDesign
        styleId={artwork}
        imageUrl={resolveBrandingLogoUrl(presentation.splitShowcaseImageUrl) ?? ""}
        side={showVisualBrand ? "left" : "right"}
        tokens={tokens}
      />
      {showVisualBrand ? (
        <div className="relative">
          <BrandPreviewLockup branding={branding} logoDetail={presentation.logoDetail} onDark />
        </div>
      ) : (
        <div className="relative" />
      )}
      {artwork !== "layered-shield" && (
        <div className="relative max-w-sm space-y-3">
          <p className="text-3xl font-semibold leading-tight">
            {panelTitle}
          </p>
          <p className="text-sm opacity-80">{panelSubtitle}</p>
        </div>
      )}
      <div className="relative flex flex-wrap gap-4 text-xs opacity-80">
        <span>{t("branding.themes.previews.login.support")}</span>
        <span>{t("branding.themes.previews.login.privacy")}</span>
        <span>{t("branding.themes.previews.login.terms")}</span>
      </div>
    </div>
  )
}

function SplitShowcaseVisualDesign({
  styleId,
  imageUrl,
  side,
  tokens,
}: {
  styleId: SplitShowcaseVisualStyle
  imageUrl: string
  side: "left" | "right"
  tokens: Record<string, string>
}) {
  const light = tokens["colors.authDecorativeLight"]
  const dark = tokens["colors.authDecorativeDark"]
  const overlay = tokens["colors.authVisualPanelOverlay"]
  const text = tokens["colors.authVisualPanelText"]

  if (styleId === "layered-shield") {
    return <LayeredShield side={side} />
  }

  if (styleId === "image") {
    return (
      <>
        {imageUrl ? (
          <>
            <img
              src={imageUrl}
              alt=""
              className="pointer-events-none absolute inset-0 size-full object-cover"
            />
            <div className="pointer-events-none absolute inset-0" style={{ backgroundColor: withAlpha(overlay, 0.42) }} />
          </>
        ) : (
          <>
            <div
              className="pointer-events-none absolute inset-0"
              style={{
                backgroundImage: `linear-gradient(135deg, ${withAlpha(light, 0.16)}, transparent 38%), linear-gradient(315deg, ${withAlpha(dark, 0.18)}, transparent 42%)`,
              }}
            />
            <div className="pointer-events-none absolute inset-0" style={{ backgroundColor: withAlpha(overlay, 0.42) }} />
          </>
        )}
      </>
    )
  }

  if (styleId === "identity-mesh") {
    const nodes = [
      ["12%", "18%", "26px"],
      ["36%", "12%", "18px"],
      ["64%", "20%", "34px"],
      ["84%", "42%", "22px"],
      ["66%", "72%", "26px"],
      ["34%", "80%", "20px"],
      ["14%", "56%", "32px"],
      ["48%", "48%", "46px"],
    ] as const
    return (
      <>
        <div
          className="pointer-events-none absolute inset-0"
          style={{
            backgroundImage: `radial-gradient(circle at 14% 20%, ${withAlpha(light, 0.22)}, transparent 28%), radial-gradient(circle at 82% 68%, ${withAlpha(dark, 0.22)}, transparent 34%), linear-gradient(135deg, ${withAlpha(overlay, 0.28)}, transparent 58%)`,
          }}
        />
        <div
          className="pointer-events-none absolute inset-0 opacity-30"
          style={{
            backgroundImage: `linear-gradient(90deg, ${withAlpha(text, 0.08)} 1px, transparent 1px), linear-gradient(${withAlpha(text, 0.08)} 1px, transparent 1px)`,
            backgroundSize: "56px 56px",
          }}
        />
        <span className="pointer-events-none absolute left-[12%] top-[18%] h-px w-[72%] rotate-[17deg]" style={{ backgroundColor: withAlpha(text, 0.16) }} />
        <span className="pointer-events-none absolute left-[13%] top-[56%] h-px w-[68%] -rotate-[13deg]" style={{ backgroundColor: withAlpha(text, 0.14) }} />
        <span className="pointer-events-none absolute left-[34%] top-[80%] h-px w-[48%] -rotate-[34deg]" style={{ backgroundColor: withAlpha(text, 0.12) }} />
        <span className="pointer-events-none absolute left-[48%] top-[16%] h-[70%] w-px rotate-[12deg]" style={{ backgroundColor: withAlpha(text, 0.12) }} />
        {nodes.map(([left, top, size], index) => (
          <span
            key={`${left}-${top}`}
            className="pointer-events-none absolute rounded-full border"
            style={{
              left,
              top,
              width: size,
              height: size,
              borderColor: withAlpha(text, 0.22),
              backgroundColor: withAlpha(index % 2 === 0 ? light : dark, 0.16),
              boxShadow: `0 0 0 6px ${withAlpha(text, 0.05)}`,
            }}
          />
        ))}
      </>
    )
  }

  if (styleId === "access-grid") {
    return (
      <>
        <div
          className="pointer-events-none absolute inset-0 opacity-25"
          style={{
            backgroundImage: `linear-gradient(${withAlpha(text, 0.12)} 1px, transparent 1px), linear-gradient(90deg, ${withAlpha(text, 0.12)} 1px, transparent 1px)`,
            backgroundSize: "40px 40px",
          }}
        />
        {[0, 1, 2, 3, 4, 5].map((item) => (
          <span
            key={item}
            className="pointer-events-none absolute rounded-md border"
            style={{
              left: `${14 + (item % 3) * 22}%`,
              top: `${18 + Math.floor(item / 3) * 28}%`,
              width: item === 1 ? "92px" : "68px",
              height: item === 1 ? "46px" : "34px",
              borderColor: withAlpha(text, item === 1 ? 0.3 : 0.16),
              backgroundColor: withAlpha(item === 1 ? light : text, item === 1 ? 0.16 : 0.07),
            }}
          />
        ))}
      </>
    )
  }

  if (styleId === "security-radar") {
    return (
      <>
        <div
          className="pointer-events-none absolute inset-0"
          style={{
            backgroundImage: `radial-gradient(circle at 58% 48%, transparent 0 21%, ${withAlpha(text, 0.08)} 21% 21.5%, transparent 21.5% 36%, ${withAlpha(text, 0.07)} 36% 36.5%, transparent 36.5% 52%, ${withAlpha(text, 0.06)} 52% 52.5%, transparent 52.5%), linear-gradient(160deg, ${withAlpha(overlay, 0.25)}, transparent)`,
          }}
        />
        <div
          className="pointer-events-none absolute left-1/2 top-1/2 size-[34rem] -translate-x-1/2 -translate-y-1/2 rounded-full"
          style={{
            background: `conic-gradient(from 24deg, ${withAlpha(light, 0.26)}, transparent 22%, ${withAlpha(text, 0.1)} 42%, transparent 64%, ${withAlpha(dark, 0.2)}, transparent 86%)`,
          }}
        />
        <span className="pointer-events-none absolute left-0 top-1/2 h-px w-full" style={{ backgroundColor: withAlpha(text, 0.08) }} />
        <span className="pointer-events-none absolute left-1/2 top-0 h-full w-px" style={{ backgroundColor: withAlpha(text, 0.08) }} />
        {[
          ["24%", "28%", light, "16px"],
          ["72%", "22%", dark, "10px"],
          ["80%", "60%", text, "12px"],
          ["44%", "70%", light, "9px"],
          ["18%", "58%", text, "7px"],
        ].map(([left, top, color, size]) => (
          <span
            key={`${left}-${top}`}
            className="pointer-events-none absolute rounded-full"
            style={{ left, top, width: size, height: size, backgroundColor: color, boxShadow: `0 0 0 8px ${withAlpha(color, 0.08)}` }}
          />
        ))}
        <div
          className="pointer-events-none absolute bottom-[14%] left-[12%] right-[12%] rounded-md border p-3"
          style={{ borderColor: withAlpha(text, 0.16), backgroundColor: withAlpha(text, 0.07) }}
        >
          <div className="grid grid-cols-4 gap-2">
            {[0, 1, 2, 3].map((item) => (
              <span key={item} className="h-9 rounded-sm border" style={{ borderColor: withAlpha(text, 0.12), backgroundColor: withAlpha(item === 2 ? light : text, item === 2 ? 0.18 : 0.08) }} />
            ))}
          </div>
        </div>
      </>
    )
  }

  if (styleId === "trust-circuit") {
    return (
      <>
        <div
          className="pointer-events-none absolute inset-0"
          style={{
            backgroundImage: `linear-gradient(90deg, transparent 0 12%, ${withAlpha(text, 0.08)} 12% 12.3%, transparent 12.3% 34%, ${withAlpha(text, 0.08)} 34% 34.3%, transparent 34.3% 66%, ${withAlpha(text, 0.08)} 66% 66.3%, transparent 66.3%), linear-gradient(145deg, ${withAlpha(overlay, 0.25)}, transparent 65%)`,
          }}
        />
        {[14, 26, 38, 50, 62, 74].map((top, index) => (
          <div
            key={top}
            className="pointer-events-none absolute"
            style={{
              left: index % 2 === 0 ? "10%" : "22%",
              right: index % 2 === 0 ? "18%" : "8%",
              top: `${top}%`,
            }}
          >
            <span
              className="absolute left-0 right-0 top-1/2 h-px"
              style={{ backgroundColor: withAlpha(text, 0.12 + index * 0.012) }}
            />
            <span
              className="absolute left-0 top-1/2 size-4 -translate-y-1/2 rounded-sm border"
              style={{ borderColor: withAlpha(text, 0.18), backgroundColor: withAlpha(index % 2 === 0 ? light : dark, 0.15) }}
            />
            <span
              className="absolute right-0 top-1/2 size-4 -translate-y-1/2 rounded-sm border"
              style={{ borderColor: withAlpha(text, 0.18), backgroundColor: withAlpha(index % 2 === 0 ? dark : light, 0.15) }}
            />
          </div>
        ))}
        {[0, 1, 2, 3].map((item) => (
          <span
            key={item}
            className="pointer-events-none absolute rounded-md border"
            style={{
              left: `${18 + item * 17}%`,
              top: `${20 + (item % 2) * 42}%`,
              width: "76px",
              height: "44px",
              borderColor: withAlpha(text, 0.16),
              backgroundColor: withAlpha(item % 2 === 0 ? light : dark, 0.11),
            }}
          />
        ))}
      </>
    )
  }

  if (styleId === "audit-trail") {
    return (
      <>
        <div
          className="pointer-events-none absolute inset-0"
          style={{
            backgroundImage: `linear-gradient(180deg, ${withAlpha(overlay, 0.24)}, transparent), linear-gradient(90deg, ${withAlpha(text, 0.05)} 1px, transparent 1px)`,
            backgroundSize: "100% 100%, 48px 48px",
          }}
        />
        <span className="pointer-events-none absolute bottom-[10%] left-[22%] top-[12%] w-px" style={{ backgroundColor: withAlpha(text, 0.18) }} />
        <span className="pointer-events-none absolute bottom-[16%] right-[18%] top-[18%] w-px" style={{ backgroundColor: withAlpha(text, 0.1) }} />
        {[0, 1, 2, 3, 4].map((item) => (
          <div
            key={item}
            className="pointer-events-none absolute rounded-md border p-3"
            style={{
              left: item % 2 === 0 ? "26%" : "44%",
              right: item % 2 === 0 ? "16%" : "8%",
              top: `${13 + item * 15}%`,
              borderColor: withAlpha(text, 0.15),
              backgroundColor: withAlpha(item % 2 === 0 ? light : dark, 0.09),
            }}
          >
            <div className="flex items-center gap-3">
              <span className="size-5 rounded-full border" style={{ borderColor: withAlpha(text, 0.2), backgroundColor: withAlpha(text, 0.08) }} />
              <span className="h-2 flex-1 rounded-full" style={{ backgroundColor: withAlpha(text, 0.18) }} />
              <span className="h-2 w-14 rounded-full" style={{ backgroundColor: withAlpha(text, 0.11) }} />
            </div>
          </div>
        ))}
      </>
    )
  }

  if (styleId === "session-orbit") {
    return (
      <>
        <div
          className="pointer-events-none absolute inset-0"
          style={{
            backgroundImage: `radial-gradient(circle at 52% 48%, ${withAlpha(light, 0.18)}, transparent 18%, ${withAlpha(text, 0.07)} 18.5%, transparent 19%, transparent 32%, ${withAlpha(text, 0.07)} 32.5%, transparent 33%, transparent 47%, ${withAlpha(text, 0.06)} 47.5%, transparent 48%), linear-gradient(145deg, ${withAlpha(overlay, 0.22)}, transparent 70%)`,
          }}
        />
        <div
          className="pointer-events-none absolute left-1/2 top-1/2 w-36 -translate-x-1/2 -translate-y-1/2 rounded-md border p-3"
          style={{ borderColor: withAlpha(text, 0.22), backgroundColor: withAlpha(light, 0.12) }}
        >
          <div className="mb-3 h-2 w-20 rounded-full" style={{ backgroundColor: withAlpha(text, 0.26) }} />
          <div className="space-y-1.5">
            <span className="block h-1.5 w-full rounded-full" style={{ backgroundColor: withAlpha(text, 0.16) }} />
            <span className="block h-1.5 w-2/3 rounded-full" style={{ backgroundColor: withAlpha(text, 0.12) }} />
          </div>
        </div>
        {[
          ["18%", "20%", "52px", "34px", dark],
          ["72%", "18%", "34px", "56px", light],
          ["78%", "66%", "54px", "34px", dark],
          ["18%", "68%", "58px", "34px", light],
          ["50%", "10%", "42px", "30px", text],
          ["46%", "80%", "42px", "30px", text],
        ].map(([left, top, width, height, color]) => (
          <span
            key={`${left}-${top}`}
            className="pointer-events-none absolute rounded-md border"
            style={{
              left,
              top,
              width,
              height,
              borderColor: withAlpha(text, 0.18),
              backgroundColor: withAlpha(color, 0.13),
              boxShadow: `0 0 0 8px ${withAlpha(color, 0.04)}`,
            }}
          />
        ))}
        <span className="pointer-events-none absolute left-[22%] top-[29%] h-px w-[56%] rotate-[14deg]" style={{ backgroundColor: withAlpha(text, 0.11) }} />
        <span className="pointer-events-none absolute left-[22%] top-[70%] h-px w-[56%] -rotate-[12deg]" style={{ backgroundColor: withAlpha(text, 0.1) }} />
      </>
    )
  }

  return (
    <>
      <span
        className="pointer-events-none absolute -right-24 -top-24 size-80 rounded-full opacity-15"
        style={{ backgroundColor: light }}
      />
      <span
        className="pointer-events-none absolute -bottom-40 -left-20 size-96 rounded-full opacity-15"
        style={{ backgroundColor: dark }}
      />
      <div
        className="pointer-events-none absolute inset-0 opacity-25"
        style={{ backgroundColor: overlay }}
      />
    </>
  )
}

export function BrandPreviewLockup({ branding, logoDetail, centered, onDark }: {
  branding: PreviewBrand
  logoDetail?: string
  centered?: boolean
  onDark?: boolean
}) {
  const logoSrc = resolveBrandingLogoUrl((onDark && branding.logoDarkUrl) || branding.logoUrl) ?? "/logo.png"
  const detail = logoDetail?.trim()

  return (
    <div className={cn("flex items-center gap-3", centered && "justify-center")}>
      <img src={logoSrc} alt="" className="h-9 w-auto max-w-40 object-contain" />
      {branding.showLogoLabel && (
        <div className="min-w-0">
          <p className={cn("truncate font-semibold", detail ? "text-sm" : "text-lg")}>{branding.logoLabel}</p>
          {detail && <p className="text-xs opacity-75">{detail}</p>}
        </div>
      )}
    </div>
  )
}
