import { useState } from "react"
import { useTranslation } from "react-i18next"
import { Eye, LogIn, Monitor, PanelsTopLeft, Smartphone } from "lucide-react"
import { SegmentedControl } from "@maintainerd/maintainerd-ui"
import { PreviewFrame } from "@/components/theme/PreviewFrame"
import { AppPreview } from "@/components/theme/AppPreview"
import { BrandPreviewLockup } from "./LoginVisualPanel"
import { SignInPreview, type SignInPreviewProps } from "./SignInPreview"

export type PreviewedApp = "sign-in" | "console"

/** The console with a theme on it. */
export function ConsolePreview({ theme, brand, isPhone }: Pick<SignInPreviewProps, "theme" | "brand" | "isPhone">) {
  const { t } = useTranslation()
  return (
    <PreviewFrame width={isPhone ? 390 : 1120} height={isPhone ? 760 : 780} className={isPhone ? "mx-auto max-w-[390px]" : undefined}>
      <AppPreview
        theme={theme}
        label={t("branding.themes.preview.consoleLabel")}
        brand={<BrandPreviewLockup branding={brand} logoDetail={isPhone ? undefined : brand.logoDetail} onDark />}
        className="rounded-none border-0"
      />
    </PreviewFrame>
  )
}

type BrandingPreviewProps = Omit<SignInPreviewProps, "label" | "isPhone" | "brand"> & {
  app: PreviewedApp
  onAppChange: (app: PreviewedApp) => void
  signInBrand: SignInPreviewProps["brand"]
  consoleBrand: SignInPreviewProps["brand"]
}

/** What is being changed, beside the settings (UIX-386). */
export function BrandingPreview({ app, onAppChange, theme, signInBrand, consoleBrand, ...signIn }: BrandingPreviewProps) {
  const { t } = useTranslation()
  const [device, setDevice] = useState<"desktop" | "phone">("desktop")
  const isPhone = device === "phone"
  return (
    <section aria-label={t("branding.themes.preview.title")} className="overflow-hidden rounded-lg border bg-card lg:sticky lg:top-20">
      <div className="flex flex-wrap items-center justify-between gap-2.5 border-b p-3">
        <SegmentedControl
          label={t("branding.themes.preview.app")}
          value={app}
          onChange={onAppChange}
          options={[
            { value: "sign-in", label: t("branding.themes.preview.signIn"), icon: LogIn },
            { value: "console", label: t("branding.themes.preview.console"), icon: PanelsTopLeft },
          ]}
        />
        <SegmentedControl
          label={t("branding.themes.preview.device")}
          value={device}
          onChange={setDevice}
          options={[
            { value: "desktop", label: t("branding.themes.preview.desktop"), icon: Monitor },
            { value: "phone", label: t("branding.themes.preview.phone"), icon: Smartphone },
          ]}
        />
      </div>
      <div className="bg-muted/40 p-4">
        {app === "console" ? (
          <ConsolePreview theme={theme} brand={consoleBrand} isPhone={isPhone} />
        ) : (
          <SignInPreview theme={theme} brand={signInBrand} label={t("branding.themes.preview.signInLabel")} isPhone={isPhone} {...signIn} />
        )}
      </div>
      <p className="flex items-center gap-2 border-t px-4 py-3 text-xs text-muted-foreground">
        <Eye aria-hidden className="size-3.5 shrink-0" />
        {t("branding.themes.preview.note")}
      </p>
    </section>
  )
}
