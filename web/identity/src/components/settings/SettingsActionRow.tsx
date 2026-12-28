import type { ComponentProps, ReactNode } from 'react'
import type { LucideIcon } from 'lucide-react'
import { ChevronRight } from 'lucide-react'
import { Button, cn } from '@maintainerd/maintainerd-ui'
import { ListingItemCard } from '@/components/details'

interface SettingsActionRowProps {
  icon: LucideIcon
  title: string
  description: string
  action?: ReactNode
  actionLabel?: string
  actionVariant?: ComponentProps<typeof Button>['variant']
  className?: string
  disabled?: boolean
  hideChevron?: boolean
  onAction?: () => void
}

export function SettingsActionRow({
  icon,
  title,
  description,
  action,
  actionLabel,
  actionVariant = 'ghost',
  className,
  disabled,
  hideChevron,
  onAction,
}: SettingsActionRowProps) {
  // No action and no label: render nothing. The fallback used to be an icon-only
  // button with no accessible name (UIX-318).
  const actionNode = action ?? (actionLabel ? (
    <Button
      type="button"
      variant={actionVariant}
      size="sm"
      className="shrink-0"
      onClick={onAction}
      disabled={disabled}
    >
      {actionLabel}
      {!hideChevron && <ChevronRight className="ml-1 size-4" />}
    </Button>
  ) : null)

  return (
    <ListingItemCard
      icon={icon}
      action={actionNode}
      iconClassName="size-10"
      contentClassName="items-center gap-4"
      // The text needs the width of a phone; the button goes under it.
      actionClassName="min-[360px]:max-sm:pl-14"
      className={cn('flex-col sm:flex-row sm:items-center', className)}
    >
      <p className="text-sm font-medium">{title}</p>
      <p className="text-sm text-muted-foreground">{description}</p>
    </ListingItemCard>
  )
}
