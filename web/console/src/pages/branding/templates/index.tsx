import { useMemo, useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useCanAccess } from "@/hooks/useAccess"
import { Palette, Plus, Search } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Card, CardContent } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { PageHeader } from "@/components/layout"
import { EmptyState } from "@/components/details"
import { useBrandings } from "@/hooks/useBranding"
import { BrandingCard } from "./components/BrandingCard"
import { brandingThemesBackState } from "./brandingNavigation"

export default function BrandingTemplatesPage({ standalone = true }: { standalone?: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { data, isLoading, isError } = useBrandings()
  const [search, setSearch] = useState("")
  const createTemplate = () => navigate("/branding/templates/create", { state: brandingThemesBackState() })
  const canCreate = useCanAccess()("/branding/templates/create")

  const brandings = useMemo(() => {
    const all = data ?? []
    const term = search.trim().toLowerCase()
    if (!term) return all
    return all.filter(
      (b) =>
        b.name?.toLowerCase().includes(term) || b.company_name?.toLowerCase().includes(term),
    )
  }, [data, search])

  const content = (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="relative w-full sm:max-w-sm">
          <Search className="absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t("branding.themes.list.searchPlaceholder")}
            className="pl-9"
          />
        </div>
        {canCreate && (
          <Button className="w-full gap-2 sm:w-auto" onClick={createTemplate}>
            <Plus className="size-4" />
            {t("branding.themes.list.newTemplate")}
          </Button>
        )}
      </div>

      {isLoading && (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {Array.from({ length: 3 }).map((_, i) => (
            <Card key={i} className="overflow-hidden py-0">
              <Skeleton className="h-20 w-full rounded-none" />
              <CardContent className="space-y-2 p-4">
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-3 w-24" />
                <Skeleton className="h-5 w-16" />
              </CardContent>
            </Card>
          ))}
        </div>
      )}

      {isError && (
        <p className="py-8 text-center text-sm text-destructive">{t("branding.themes.list.loadError")}</p>
      )}

      {data && brandings.length === 0 && (
        <EmptyState
          icon={Palette}
          title={search ? t("branding.themes.list.noMatchesTitle") : t("branding.themes.list.emptyTitle")}
          description={
            search
              ? t("branding.themes.list.noMatchesDescription")
              : t("branding.themes.list.emptyDescription")
          }
          action={
            !search && canCreate ? (
              <Button size="sm" className="gap-2" onClick={createTemplate}>
                <Plus className="size-4" />
                {t("branding.themes.list.newTemplate")}
              </Button>
            ) : undefined
          }
        />
      )}

      {brandings.length > 0 && (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {brandings.map((b) => (
            <BrandingCard key={b.branding_id} branding={b} />
          ))}
        </div>
      )}
    </div>
  )

  if (!standalone) return content

  return (
    <div className="mx-auto flex w-full max-w-6xl flex-col gap-4">
      <div className="flex items-start justify-between gap-4">
        <PageHeader
          title={t("branding.themes.page.title")}
          description={t("branding.themes.page.description")}
        />
      </div>
      {content}
    </div>
  )
}
