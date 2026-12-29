import { useState } from "react"
import { useNavigate } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { useForm, type Resolver } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import * as yup from "yup"
import { AlertTriangle, TriangleAlert } from "lucide-react"
import {
  Button,
  Card,
  CardContent,
  CardHeader,
  Alert,
  AlertDescription,
  AlertTitle,
} from "@maintainerd/maintainerd-ui"
import { CardTitle } from "@/components/card/CardTitle"
import { DetailsContainer } from "@/components/container"
import { FormPageHeader } from "@/components/header"
import { FormPage, FormSelectField, FormSubmitButton, type SelectOption, applyServerErrors, FormErrorSummary } from "@/components/form"
import { FormEmailField } from "@/components/inputs"
import { useSendInvite } from "@/hooks/useInvites"
import { useRegistrationFlows } from "@/hooks/useRegistrationFlows"
import { useClientUris } from "@/hooks/useClients"
import { useEmailConfigStatus } from "@/hooks/useNotifier"
import { useToast } from "@/hooks/useToast"
import { useUnsavedChangesGuard } from "@/hooks/useUnsavedChangesGuard"
import { ConfirmationDialog } from "@/components/dialog"
import { lazyT } from "@/i18n"

const inviteSchema = yup.object({
  email: yup.string().trim().required(lazyT("invitations.form.validation.emailRequired")).email(lazyT("invitations.form.validation.emailInvalid")),
})

type InviteFormData = { email: string }

const NO_FLOW = "__none__"

export default function InviteForm() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { showSuccess, showError, parseError } = useToast()
  const listUrl = `/invites`

  const sendMutation = useSendInvite()
  const [registrationFlowId, setRegistrationFlowId] = useState<string>(NO_FLOW)
  const [callbackUrl, setCallbackUrl] = useState<string>("")

  const { data: emailStatus } = useEmailConfigStatus()
  const emailNotConfigured = emailStatus ? !emailStatus.configured : false

  const { data: flowsData } = useRegistrationFlows({ page: 1, limit: 100, sort_by: "name", sort_order: "asc", status: "active" })
  const flowOptions: SelectOption[] = [
    { value: NO_FLOW, label: t("invitations.form.flowNone") },
    ...(flowsData?.rows ?? []).map((f) => ({ value: f.registration_flow_id, label: f.name })),
  ]

  // A custom flow's callback must be one of its client's registered redirect
  // URIs (a dropdown, not free text — the backend enforces this too). No-flow
  // invites have no callback: the user lands on the normal post-registration
  // destination (profile if auto-authenticated, else the login/success page).
  const selectedFlow =
    registrationFlowId !== NO_FLOW
      ? (flowsData?.rows ?? []).find((f) => f.registration_flow_id === registrationFlowId)
      : undefined
  const { data: clientUris } = useClientUris(selectedFlow?.client_id ?? "")
  const redirectUriOptions: SelectOption[] = (clientUris?.uris ?? [])
    .filter((u) => u.type === "redirect_uri")
    .map((u) => ({ value: u.uri, label: u.uri }))

  const {
    register,
    handleSubmit,
    setError,
    formState: { errors, isSubmitting, isDirty },
  } = useForm<InviteFormData>({
    resolver: yupResolver(inviteSchema) as unknown as Resolver<InviteFormData>,
    defaultValues: { email: "" },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  const isLoading = sendMutation.isPending || isSubmitting

  const { guard, isPromptOpen, confirmLeave, cancelLeave } = useUnsavedChangesGuard(isDirty)

  const onSubmit = async (data: InviteFormData) => {
    try {
      await sendMutation.mutateAsync({
        email: data.email.trim(),
        registration_flow_id: registrationFlowId !== NO_FLOW ? registrationFlowId : undefined,
        callback_url: registrationFlowId !== NO_FLOW ? callbackUrl || undefined : undefined,
      })
      showSuccess(t("invitations.toasts.sent", { email: data.email.trim() }))
      navigate(listUrl)
    } catch (error) {
      applyServerErrors(parseError(error), setError, { email: "email" }, [["email", "email"]])
      showError(error)
    }
  }

  return (
    <DetailsContainer>
      <div className="flex flex-col gap-6">
        <FormPageHeader
          backUrl={listUrl}
          backLabel={t("invitations.form.backLabel")}
          onBack={() => guard(() => navigate(listUrl))}
          title={t("invitations.form.title")}
          description={t("invitations.form.description")}
        />

        {emailNotConfigured && (
          <Alert variant="destructive">
            <AlertTriangle className="h-4 w-4" />
            <AlertTitle>{t("invitations.form.emailNotConfiguredTitle")}</AlertTitle>
            <AlertDescription className="flex flex-col items-start gap-2">
              <span>{t("invitations.form.emailNotConfiguredBody")}</span>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => navigate(`/messaging?tab=email`)}
              >
                {t("invitations.form.configureEmail")}
              </Button>
            </AlertDescription>
          </Alert>
        )}

        <FormPage onSubmit={handleSubmit(onSubmit)}>
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t("invitations.form.cardTitle")}</CardTitle>
              <p className="text-sm text-muted-foreground">{t("invitations.form.cardDescription")}</p>
            </CardHeader>
            <CardContent className="space-y-4">
              <FormEmailField
                label={t("invitations.form.emailLabel")}
                placeholder={t("invitations.form.emailPlaceholder")}
                required
                disabled={isLoading}
                error={errors.email?.message}
                {...register("email")}
              />

              <FormSelectField
                label={t("invitations.form.flowLabel")}
                placeholder={t("invitations.form.flowPlaceholder")}
                options={flowOptions}
                value={registrationFlowId}
                onValueChange={(v) => { setRegistrationFlowId(v); setCallbackUrl("") }}
                disabled={isLoading}
                description={t("invitations.form.flowDescription")}
              />

              {registrationFlowId !== NO_FLOW && (
                <FormSelectField
                  label={t("invitations.form.callbackLabel")}
                  placeholder={redirectUriOptions.length ? t("invitations.form.callbackPlaceholder") : t("invitations.form.callbackNoUris")}
                  options={redirectUriOptions}
                  value={callbackUrl}
                  onValueChange={setCallbackUrl}
                  disabled={isLoading || redirectUriOptions.length === 0}
                  description={t("invitations.form.callbackDescription")}
                />
              )}
            </CardContent>
          </Card>

          <FormErrorSummary errors={errors} />
          <div data-form-actions className="flex flex-wrap justify-end gap-3">
            <Button
              type="button"
              variant="outline"
              onClick={() => guard(() => navigate(listUrl))}
              disabled={isLoading}
            >
              {t("common.actions.cancel")}
            </Button>
            <FormSubmitButton isSubmitting={isLoading} submitText={t("invitations.form.submit")} />
          </div>
        </FormPage>

        <ConfirmationDialog
          open={isPromptOpen}
          onOpenChange={(open) => { if (!open) cancelLeave() }}
          onConfirm={confirmLeave}
          icon={TriangleAlert}
          tone="warning"
          title={t("invitations.discardDialog.title")}
          description={t("invitations.discardDialog.description")}
          confirmText={t("invitations.discardDialog.confirm")}
          cancelText={t("invitations.discardDialog.cancel")}
          variant="destructive"
        />
      </div>
    </DetailsContainer>
  )
}
