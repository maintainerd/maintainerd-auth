import { useEffect, useMemo, useState } from "react"
import { useNavigate } from "react-router-dom"
import { Search } from "lucide-react"
import { useTranslation } from "react-i18next"

import {
  cn,
  Button,
  Popover,
  PopoverContent,
  PopoverTrigger,
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@maintainerd/maintainerd-ui"
import featureIndex from "@/data/features.json"
import { useCanAccess } from "@/hooks/useAccess"
import { SEARCH_SHORTCUT_KEY } from "./searchShortcut"

interface ScoredFeature {
  label: string
  path: string
  keywords: string[]
  score: number
  category: string
}

type Feature = (typeof featureIndex.categories)[number]["features"][number] & { access?: string }

/** Words without case or plural, so that "password policy" finds "Password Policies". */
const words = (text: string) =>
  text.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean).map((word) => word.replace(/ies$/, "y").replace(/(?<=..)s$/, ""))

/** 0 unless every word of the query starts a word of the label or of a keyword. */
function scoreFeature(feat: Feature, query: string): number {
  const label = words(feat.label)
  const keywords = feat.keywords.flatMap(words)
  let score = label.join(" ").startsWith(words(query).join(" ")) ? 100 : 0
  for (const word of words(query)) {
    if (label.some((w) => w.startsWith(word))) score += 50
    else if (keywords.some((w) => w.startsWith(word))) score += 20
    else return 0
  }
  return score
}

// Feature search is a static, client-side index (src/data/features.json): the
// routes an operator can reach, with labels and keywords to match against. It
// never calls the API — there is nothing to load, and the index is the single
// place new pages register themselves for search.
export function FeatureSearch({ className }: { className?: string }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState("")
  const navigate = useNavigate()
  const canAccess = useCanAccess()

  useEffect(() => {
    if (!open) return
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape") { setOpen(false); setQuery("") }
    }
    document.addEventListener("keydown", onKeyDown)
    return () => document.removeEventListener("keydown", onKeyDown)
  }, [open])

  useEffect(() => {
    const onGlobalKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault()
        setQuery("")
        setOpen(true)
      }
    }
    document.addEventListener("keydown", onGlobalKeyDown)
    return () => document.removeEventListener("keydown", onGlobalKeyDown)
  }, [])

  const results = useMemo(() => {
    const q = query.trim()
    if (words(q).length === 0) return { scored: [] as ScoredFeature[], grouped: new Map<string, ScoredFeature[]>() }

    const scored: ScoredFeature[] = []
    for (const cat of featureIndex.categories) {
      for (const feat of cat.features) {
        // Never offer a page the caller cannot open (UIX-009).
        if (!canAccess((feat as Feature).access ?? feat.path.split("?")[0])) continue
        const score = scoreFeature(feat, q)
        if (score > 0) {
          scored.push({ ...feat, score, category: cat.name })
        }
      }
    }
    scored.sort((a, b) => b.score - a.score || a.label.localeCompare(b.label))

    const grouped = new Map<string, ScoredFeature[]>()
    for (const item of scored) {
      const list = grouped.get(item.category)
      if (list) list.push(item)
      else grouped.set(item.category, [item])
    }
    return { scored, grouped }
  }, [query, canAccess])

  const select = (path: string) => {
    setOpen(false)
    setQuery("")
    navigate(path)
  }

  return (
    <div className={cn("min-w-0", className)}>
      <Popover open={open} onOpenChange={(v) => { setOpen(v); if (!v) setQuery("") }}>
        <PopoverTrigger asChild>
          <Button
            data-console-top-search-trigger
            variant="ghost"
            role="combobox"
            aria-expanded={open}
            aria-label={t("components.featureSearch.label")}
            className="h-10 w-full justify-center gap-2 border border-[var(--md-top-search-border)] bg-[var(--md-top-search-bg)] px-0 text-sm text-[var(--md-top-search-text)] md:justify-start md:px-3 hover:bg-[var(--md-top-search-hover)] hover:text-[var(--md-top-search-text)] data-[state=open]:bg-[var(--md-top-search-hover)] data-[state=open]:text-[var(--md-top-search-text)]"
          >
            <Search className="size-4 shrink-0 opacity-60" />
            <span className="hidden min-w-0 flex-1 truncate text-left font-medium md:inline">
              {t("components.featureSearch.label")}
            </span>
            <kbd className="hidden h-5 items-center gap-0.5 rounded border border-current/25 bg-transparent px-1.5 font-sans text-[10px] text-inherit md:inline-flex">
              {t(SEARCH_SHORTCUT_KEY)}
            </kbd>
          </Button>
        </PopoverTrigger>

        <PopoverContent className="w-96 max-w-[calc(100vw-2rem)] p-0" align="start">
          <Command shouldFilter={false}>
            <CommandInput
              value={query}
              onValueChange={setQuery}
              placeholder={t("components.featureSearch.placeholder")}
              // eslint-disable-next-line jsx-a11y/no-autofocus -- the search popover opens to type a query
              autoFocus
            />
            <CommandList>
              {!query.trim() ? (
                <p className="py-6 text-center text-sm text-muted-foreground">
                  {t("components.featureSearch.hint")}
                </p>
              ) : results.scored.length === 0 ? (
                <CommandEmpty>{t("components.featureSearch.empty")}</CommandEmpty>
              ) : (
                [...results.grouped.entries()].map(([category, items]) => (
                  <CommandGroup key={category} heading={category}>
                    {items.map((item) => (
                      <CommandItem
                        key={item.path}
                        value={item.label}
                        onSelect={() => select(item.path)}
                        className="cursor-pointer gap-2"
                      >
                        <Search className="size-3.5 shrink-0 text-muted-foreground" />
                        <span className="truncate">{item.label}</span>
                      </CommandItem>
                    ))}
                  </CommandGroup>
                ))
              )}
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
    </div>
  )
}
