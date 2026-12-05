import { useEffect, useMemo } from "react"
import { useLocation, useNavigate, useParams } from "react-router-dom"
import { Controller, useForm } from "react-hook-form"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import { FormSelectField, FormSubmitButton, FormSwitchField, type SelectOption } from "@/components/form"
import { ConfirmationDialog } from "@/components/dialog"
import { useCreateEventRoute, useEventRoute, useEventRoutes, useUpdateEventRoute } from "@/hooks/useEventRoutes"
import { useEventTypes } from "@/hooks/useEventTypes"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { EVENT_ROUTES_LIST_URL } from "../eventRouteNavigation"

interface EventRouteFormData {
  eventTypeId: string
  enabled: boolean
}

// Create picks the event type to publish (one route per type); edit turns the
// route on or off, the one thing the API lets change (D6).
export default function EventRouteForm() {
  const { routeId } = useParams<{ routeId?: string }>()
  const navigate = useNavigate()
  const location = useLocation()
  const { showSuccess, showError } = useToast()
  const isEditing = Boolean(routeId)
  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? EVENT_ROUTES_LIST_URL
  const backLabel = navState?.backLabel ?? "Back to Event Routes"

  const { data: route, isLoading: isLoadingRoute } = useEventRoute(routeId)
  const { data: routes } = useEventRoutes()
  const { data: eventTypes } = useEventTypes()
  const createMutation = useCreateEventRoute()
  const updateMutation = useUpdateEventRoute()

  const { control, handleSubmit, reset, formState: { errors, isSubmitting, isDirty } } = useForm<EventRouteFormData>({
    defaultValues: { eventTypeId: "", enabled: true },
  })

  useEffect(() => {
    if (route) reset({ eventTypeId: route.event_type_id, enabled: route.enabled })
  }, [route, reset])

  // A type that already has a route cannot get a second one.
  const typeOptions: SelectOption[] = useMemo(() => {
    const routed = new Set((routes ?? []).map((r) => r.event_type_id))
    return (eventTypes ?? [])
      .filter((t) => !routed.has(t.uuid))
      .map((t) => ({ value: t.uuid, label: t.key }))
  }, [routes, eventTypes])

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)
  const busy = isLoadingRoute || isSubmitting || createMutation.isPending || updateMutation.isPending

  const onSubmit = async (data: EventRouteFormData) => {
    try {
      if (isEditing && routeId) {
        await updateMutation.mutateAsync({ uuid: routeId, data: { enabled: data.enabled } })
        showSuccess("Route updated")
      } else {
        await createMutation.mutateAsync({ event_type_id: data.eventTypeId })
        showSuccess("Route created")
      }
      navigate(backTo)
    } catch (error) {
      showError(error, "Failed to save route")
    }
  }

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <FormPageHeader
          backUrl={backTo}
          backLabel={backLabel}
          onBack={() => guard(() => navigate(backTo))}
          title={isEditing ? `Edit ${route?.event_type_key ?? "Route"}` : "Create Event Route"}
          description={
            isEditing
              ? "Turn publishing of this event type on or off"
              : "Publish an event type to the RabbitMQ message broker"
          }
        />

        <form onSubmit={handleSubmit(onSubmit)} className="space-y-6" key={routeId || "create"}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">Route</CardTitle>
              <p className="text-sm text-muted-foreground">Events of this type are published to RabbitMQ.</p>
            </CardHeader>
            <CardContent className="space-y-4">
              {isEditing ? (
                <div className="space-y-1">
                  <p className="text-sm font-medium">Event type</p>
                  <code className="rounded bg-muted px-2 py-0.5 font-mono text-sm">{route?.event_type_key ?? "…"}</code>
                </div>
              ) : (
                <Controller
                  name="eventTypeId"
                  control={control}
                  rules={{ required: "Event type is required" }}
                  render={({ field }) => (
                    <FormSelectField
                      label="Event type"
                      placeholder={typeOptions.length ? "Select an event type" : "Every event type already has a route"}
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
                      label="Enabled"
                      description="Publish this event type while the route is enabled."
                      checked={field.value}
                      onCheckedChange={field.onChange}
                      disabled={busy}
                    />
                  )}
                />
              )}
            </CardContent>
          </Card>

          <div className="flex justify-end gap-3">
            <Button type="button" variant="outline" onClick={() => guard(() => navigate(backTo))} disabled={busy}>
              Cancel
            </Button>
            <FormSubmitButton
              isSubmitting={busy}
              submittingText="Saving…"
              submitText={isEditing ? "Update Route" : "Create Route"}
            />
          </div>
        </form>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          title="Discard changes?"
          description="You have unsaved changes. If you leave now, they will be lost."
          confirmText="Discard changes"
          cancelText="Keep editing"
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
