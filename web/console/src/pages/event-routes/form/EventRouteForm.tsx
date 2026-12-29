import { TriangleAlert } from "lucide-react"
import { useEffect, useMemo } from "react"
import { useLocation, useNavigate, useParams } from "react-router-dom"
import { Controller, useForm } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { Button, Card, CardContent, CardHeader } from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailsContainer } from "@/components/container"
import { RecordUnavailable } from "@/components/details"
import { FormPageHeader } from "@/components/header"
import { FormPage, FormSelectField, FormSubmitButton, FormSwitchField, type SelectOption } from "@/components/form"
import { ConfirmationDialog } from "@/components/dialog"
import { useCreateEventRoute, useEventRoute, useEventRoutes, useUpdateEventRoute } from "@/hooks/useEventRoutes"
import { useEventTypes } from "@/hooks/useEventTypes"
import { useToast } from "@/hooks/useToast"
import { errorKind } from "@/services/api/errors"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { EVENT_ROUTES_LIST_URL } from "../eventRouteNavigation"

const LOADING_PLACEHOLDER = "…"

interface EventRouteFormData {
  eventTypeId: string
  enabled: boolean
}

// Create picks the event type to publish (one route per type); edit turns the
// route on or off, the one thing the API lets change (D6).
export default function EventRouteForm() {
  const { t } = useTranslation()
  const { routeId } = useParams<{ routeId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError } = useToast()
  const isEditing = Boolean(routeId)
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? EVENT_ROUTES_LIST_URL
  const backLabel = navState?.backLabel ?? t("eventRoutes.navigation.backToList")

  const { data: route, isLoading: isLoadingRoute, error: loadError } = useEventRoute(routeId)
  const { data: routes, refetch: refetchRoutes } = useEventRoutes()
  const { data: eventTypes } = useEventTypes()
  const createMutation = useCreateEventRoute()
  const updateMutation = useUpdateEventRoute()

  const { control, handleSubmit, reset, setError, setValue, formState: { errors, isSubmitting, isDirty } } = useForm<EventRouteFormData>({
    defaultValues: { eventTypeId: "", enabled: true },
  })

  useEffect(() => {
    if (route) reset({ eventTypeId: route.event_type_id, enabled: route.enabled })
  }, [route, reset])

  // A type that already has a route cannot get a second one.
  const typeOptions: SelectOption[] = useMemo(() => {
    const routed = new Set((routes ?? []).map((r) => r.event_type_id))
    return (eventTypes ?? [])
      .filter((type) => !routed.has(type.uuid))
      .map((type) => ({ value: type.uuid, label: type.key }))
  }, [routes, eventTypes])

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)
  const busy = isLoadingRoute || isSubmitting || createMutation.isPending || updateMutation.isPending

  const routeMissing = isEditing && !isLoadingRoute && !route

  const onSubmit = async (data: EventRouteFormData) => {
    try {
      if (isEditing && routeId) {
        await updateMutation.mutateAsync({ uuid: routeId, data: { enabled: data.enabled } })
        showSuccess(t("eventRoutes.form.toast.updated"))
      } else {
        await createMutation.mutateAsync({ event_type_id: data.eventTypeId })
        showSuccess(t("eventRoutes.form.toast.created"))
      }
      navigate(backTo)
    } catch (error) {
      // 409: another admin routed this type first. Say so on the field, and
      // refresh the routes so the type is no longer offered (UIX-271).
      if (!isEditing && errorKind(error) === "conflict") {
        setValue("eventTypeId", "")
        setError("eventTypeId", { type: "server", message: t("eventRoutes.form.eventType.duplicate") })
        void refetchRoutes()
        return
      }
      showError(error, t("eventRoutes.form.toast.saveFailed"))
    }
  }

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <FormPageHeader
          backUrl={backTo}
          backLabel={backLabel}
          onBack={() => guard(() => navigate(backTo))}
          title={isEditing ? t("eventRoutes.form.editTitle", { name: route?.event_type_key ?? t("eventRoutes.form.routeFallback") }) : t("eventRoutes.form.createTitle")}
          description={
            isEditing
              ? t("eventRoutes.form.editDescription")
              : t("eventRoutes.form.createDescription")
          }
        />

        {routeMissing ? (
          <RecordUnavailable error={loadError} notFoundTitle={t("eventRoutes.form.notFoundTitle")} notFoundDescription={t("eventRoutes.form.notFoundDescription")} backLabel={backLabel} onBack={() => navigate(backTo)} />
        ) : (
        <FormPage onSubmit={handleSubmit(onSubmit)} key={routeId || "create"}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("eventRoutes.form.card.title")}</CardTitle>
              <p className="text-sm text-muted-foreground">{t("eventRoutes.form.card.description")}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              {isEditing ? (
                <div className="space-y-1">
                  <p className="text-sm font-medium">{t("eventRoutes.form.eventType.label")}</p>
                  <code className="rounded bg-muted px-2 py-0.5 font-mono text-sm break-all">{route?.event_type_key ?? LOADING_PLACEHOLDER}</code>
                </div>
              ) : (
                <Controller
                  name="eventTypeId"
                  control={control}
                  rules={{ required: t("eventRoutes.form.eventType.required") }}
                  render={({ field }) => (
                    <FormSelectField
                      label={t("eventRoutes.form.eventType.label")}
                      placeholder={typeOptions.length ? t("eventRoutes.form.eventType.placeholder") : t("eventRoutes.form.eventType.allRouted")}
                      options={typeOptions}
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={busy || typeOptions.length === 0}
                      error={errors.eventTypeId?.message}
                      required
                    />
                  )}
                />
              )}
              {isEditing && (
                <Controller
                  name="enabled"
                  control={control}
                  render={({ field }) => (
                    <FormSwitchField
                      label={t("eventRoutes.form.enabled.label")}
                      description={t("eventRoutes.form.enabled.description")}
                      checked={field.value}
                      onCheckedChange={field.onChange}
                      disabled={busy}
                    />
                  )}
                />
              )}
            </CardContent>
          </Card>

          <div data-form-actions className="flex flex-wrap justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={busy}>
              {t("common.actions.cancel")}
            </Button>
            <FormSubmitButton
              isSubmitting={busy}
              submittingText={t("eventRoutes.form.saving")}
              submitText={isEditing ? t("eventRoutes.form.update") : t("eventRoutes.form.create")}
            />
          </div>
        </FormPage>
        )}

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
          title={t("eventRoutes.form.discard.title")}
          description={t("eventRoutes.form.discard.description")}
          confirmText={t("eventRoutes.form.discard.confirm")}
          cancelText={t("eventRoutes.form.discard.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
