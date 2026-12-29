import { Fragment, useState } from "react"
import { Trans, useTranslation } from "react-i18next"
import { ChevronDown, ChevronRight, FileText, KeyRound, Shield, Target } from "lucide-react"
import { Button } from "@maintainerd/maintainerd-ui"
import { InformationCard } from "@/components/card"
import { EmptyState, StatusBadge } from "@/components/details"
import i18n from "@/i18n"
import type { PolicyStatement } from "@/services/api/policies/types"

interface PolicyStatementsTabProps {
  documentVersion: string
  statements: PolicyStatement[]
}

type TokenKind = "action" | "resource"

export function PolicyStatementsTab({ documentVersion, statements }: PolicyStatementsTabProps) {
  const { t } = useTranslation()
  const [expandedStatements, setExpandedStatements] = useState<Set<number>>(() => new Set())

  const toggleStatement = (index: number) => {
    const nextExpanded = new Set(expandedStatements)
    if (nextExpanded.has(index)) nextExpanded.delete(index)
    else nextExpanded.add(index)
    setExpandedStatements(nextExpanded)
  }

  if (statements.length === 0) {
    return (
      <InformationCard
        title={t("policies.statementsTab.title")}
        description={t("policies.statementsTab.emptyCardDescription")}
        icon={FileText}
        action={<DocumentBadge version={documentVersion} />}
      >
        <EmptyState
          icon={FileText}
          title={t("policies.statementsTab.emptyTitle")}
          description={t("policies.statementsTab.emptyDescription")}
        />
      </InformationCard>
    )
  }

  return (
    <InformationCard
      title={t("policies.statementsTab.title")}
      description={t("policies.statementsTab.description")}
      icon={FileText}
      action={<DocumentBadge version={documentVersion} />}
    >
      <div className="space-y-3">
        {statements.map((statement, index) => (
          <PolicyStatementItem
            key={`${statement.effect}-${index}`}
            statement={statement}
            index={index}
            isExpanded={expandedStatements.has(index)}
            onToggle={() => toggleStatement(index)}
          />
        ))}
        <p className="flex items-start gap-2.5 rounded-lg border bg-muted/40 px-4 py-3.5 text-sm text-muted-foreground">
          <Shield className="mt-0.5 size-4 shrink-0" aria-hidden />
          <span><Trans i18nKey="policies.statementsTab.elseRefused" components={{ strong: <strong className="font-semibold text-foreground" /> }} /></span>
        </p>
      </div>
    </InformationCard>
  )
}

function DocumentBadge({ version }: { version: string }) {
  const { t } = useTranslation()
  return (
    <StatusBadge status="inactive" label={t("policies.statementsTab.document", { version })} />
  )
}

interface PolicyStatementItemProps {
  statement: PolicyStatement
  index: number
  isExpanded: boolean
  onToggle: () => void
}

function PolicyStatementItem({ statement, index, isExpanded, onToggle }: PolicyStatementItemProps) {
  const { t } = useTranslation()
  const isAllow = statement.effect === "allow"
  const wildcards = countWildcards([...statement.action, ...statement.resource])

  return (
    <div data-md-listing-item className="rounded-lg border p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-base leading-[2.1]">
            <StatusBadge status={statement.effect} className="mr-2 px-3 py-1 text-[13px]" />
            <Trans
              i18nKey={isAllow ? "policies.statementsTab.sentenceAllow" : "policies.statementsTab.sentenceDeny"}
              components={{
                actions: <TokenChips tokens={statement.action} everything={t("policies.statementsTab.everyAction")} />,
                resources: <TokenChips tokens={statement.resource} everything={t("policies.statementsTab.everyResource")} />,
              }}
            />
          </p>
          <div className="mt-1.5 flex flex-wrap items-center gap-x-4.5 gap-y-1 text-[13px] text-muted-foreground">
            <span>{t("policies.statementsTab.statement", { number: String(index + 1).padStart(2, "0") })}</span>
            {statement.sid && <span className="font-mono text-xs">{statement.sid}</span>}
            {wildcards > 0 && <span>{t("policies.statementsTab.wildcards", { count: wildcards })}</span>}
            {!isAllow && <span>{t("policies.statementsTab.overridesAllows")}</span>}
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-2">
          <Button
            variant="ghost"
            size="sm"
            className="h-8 w-8 p-0"
            aria-expanded={isExpanded}
            onClick={onToggle}
          >
            <span className="sr-only">{isExpanded ? t("policies.statementsTab.collapse") : t("policies.statementsTab.expand")}</span>
            {isExpanded ? <ChevronDown className="size-4" /> : <ChevronRight className="size-4" />}
          </Button>
        </div>
      </div>

      {isExpanded && (
        <div className="mt-4 border-t pt-4">
          <div className="mb-3">
            <h3 className="text-sm font-semibold">{t("policies.statementsTab.matchedPatterns")}</h3>
            <p className="text-sm text-muted-foreground">
              {t("policies.statementsTab.matchedPatternsDescription")}
            </p>
          </div>

          <div className="space-y-4">
            <PatternGroup
              icon={Target}
              title={t("policies.statementsTab.resources")}
              description={t("policies.statementsTab.resourcesDescription")}
              tokens={statement.resource}
              kind="resource"
            />
            <PatternGroup
              icon={KeyRound}
              title={t("policies.statementsTab.actions")}
              description={t("policies.statementsTab.actionsDescription")}
              tokens={statement.action}
              kind="action"
            />
          </div>
        </div>
      )}
    </div>
  )
}

/** Patterns in a sentence before "and more": the rest is in the open statement. */
const SHOWN_TOKENS = 6

/** The actions or resources of a sentence: chips with commas for whoever hears it. */
function TokenChips({ tokens, everything }: { tokens: string[]; everything: string }) {
  const { t } = useTranslation()
  const rest = tokens.length - SHOWN_TOKENS
  return (
    <>
      {tokens.slice(0, SHOWN_TOKENS).map((token, index) => (
        <Fragment key={`${token}-${index}`}>
          {index > 0 && <span className="text-muted-foreground">, </span>}
          <span className="rounded-md bg-[var(--md-icon-container-bg,var(--tint))] px-2 py-1 font-mono text-[13px] text-[var(--md-icon-container-text,var(--tint-foreground))] [overflow-wrap:anywhere]">
            {token.trim() === "*" ? everything : token}
          </span>
        </Fragment>
      ))}
      {rest > 0 && <span className="text-muted-foreground"> {t("policies.statementsTab.more", { count: rest })}</span>}
    </>
  )
}

function PatternGroup({
  icon: Icon,
  title,
  description,
  tokens,
  kind,
}: {
  icon: typeof KeyRound
  title: string
  description: string
  tokens: string[]
  kind: TokenKind
}) {
  return (
    <div className="space-y-3">
      <div>
        <div className="flex items-center gap-2">
          <Icon className="size-4 text-muted-foreground" />
          <h4 className="text-sm font-semibold">{title}</h4>
          <StatusBadge status="inactive" label={`${tokens.length}`} />
        </div>
        <p className="mt-1 text-sm text-muted-foreground">{description}</p>
      </div>

      <div className="space-y-2">
        {tokens.map((token, index) => (
          <PatternRow key={`${token}-${index}`} token={token} kind={kind} />
        ))}
      </div>
    </div>
  )
}

function PatternRow({ token, kind }: { token: string; kind: TokenKind }) {
  const { t } = useTranslation()
  const value = token.trim()
  const isGlobalWildcard = value === "*"
  const isWildcard = value.includes("*")

  return (
    <div data-md-listing-nested className="flex items-start justify-between gap-3 rounded-md border bg-background p-3">
      <div className="min-w-0 space-y-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="break-all font-mono text-sm font-medium">{value}</span>
          {isWildcard && (
            <StatusBadge
              status={isGlobalWildcard ? "configuring" : "pending"}
              label={isGlobalWildcard ? t("policies.statementsTab.globalWildcard") : t("policies.statementsTab.wildcard")}
            />
          )}
        </div>
        <p className="text-sm text-muted-foreground">{describePattern(value, kind)}</p>
      </div>
    </div>
  )
}

function describePattern(value: string, kind: TokenKind): string {
  if (value === "*") {
    return kind === "action"
      ? i18n.t("policies.statementsTab.pattern.everyAction")
      : i18n.t("policies.statementsTab.pattern.everyResource")
  }
  if (value.includes("*")) return i18n.t("policies.statementsTab.pattern.wildcard")

  const separator = value.indexOf(":")
  if (separator === -1) {
    return kind === "action"
      ? i18n.t("policies.statementsTab.pattern.exactAction")
      : i18n.t("policies.statementsTab.pattern.exactResource")
  }

  const namespace = value.slice(0, separator)
  const target = value.slice(separator + 1)
  return kind === "action"
    ? i18n.t("policies.statementsTab.pattern.namespaceAction", { namespace, target })
    : i18n.t("policies.statementsTab.pattern.namespaceResource", { namespace, target })
}

function countWildcards(tokens: string[]) {
  return tokens.filter((token) => token.includes("*")).length
}
