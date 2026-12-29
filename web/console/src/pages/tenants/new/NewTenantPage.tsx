import { useState } from "react"
import { TriangleAlert } from "lucide-react"
import { useForm } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { useTranslation } from "react-i18next"
import { useLocation, useNavigate } from "react-router-dom"
import { Alert, AlertDescription, Button, Label } from "@maintainerd/maintainerd-ui"
import { FormInputField, FormTextareaField, WizardPage, applyServerErrors } from "@/components/form"
import { CopyableCode, FormSlugField } from "@/components/inputs"
import { useControlledMode } from "@/hooks/useSetup"
import { useSetFirstOwner } from "@/hooks/useTenantMembers"
import { useCreateTenant } from "@/hooks/useTenants"
import { useToast } from "@/hooks/useToast"
import { nameFromDisplayName } from "@/lib/nameFromDisplayName"
import { createTenantSchema, type CreateTenantFormData } from "@/lib/validations"
import type { TenantEntity } from "@/services/api/tenants/types"
import { TENANT_FIELD_MAP, tenantErrorHints } from "../form/tenantErrors"
import { FirstOwnerFields } from "./FirstOwnerFields"
import { isOwnerComplete, type FirstOwner } from "./firstOwner"

/** Creates a tenant step by step (UIX-389): what it is called, then who runs it. */
export default function NewTenantPage() {
  const [round, setRound] = useState(0)
  return <NewTenantWizard key={round} onAgain={() => setRound(round + 1)} />
}

function NewTenantWizard({ onAgain }: { onAgain: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { showError, parseError } = useToast()
  // TEN-017: on a controlled instance core owns create and rename; the backend refuses both.
  const isControlled = useControlledMode()
  const createTenant = useCreateTenant()
  const setFirstOwner = useSetFirstOwner()
  const [step, setStep] = useState(0)
  const [isOwnName, setIsOwnName] = useState(false)
  const [owner, setOwner] = useState<FirstOwner>({ kind: "invite", email: "", userId: "" })
  const [ownerError, setOwnerError] = useState<string>()
  const [created, setCreated] = useState<{ tenant: TenantEntity; problem?: string } | null>(null)
  const { register, trigger, getValues, setValue, setError, formState: { errors, isDirty } } = useForm<CreateTenantFormData>({
    resolver: yupResolver(createTenantSchema),
    // Not a choice: a tenant is always created pending and becomes active when
    // its first owner is assigned (MTN-018, UIX-263).
    defaultValues: { name: "", display_name: "", description: "", status: "pending" },
    mode: "onTouched",
    reValidateMode: "onChange",
  })

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? "/tenants"
  const isBusy = createTenant.isPending || setFirstOwner.isPending

  const create = async () => {
    if (!isOwnerComplete(owner)) return setOwnerError(t(owner.kind === "invite" ? "tenants.wizard.owner.emailInvalid" : "tenants.wizard.owner.pick"))
    let tenant: TenantEntity
    try {
      tenant = await createTenant.mutateAsync({ ...getValues(), status: "pending" })
    } catch (error) {
      setStep(0)
      applyServerErrors(parseError(error), setError, TENANT_FIELD_MAP, tenantErrorHints())
      return showError(error)
    }
    // The tenant exists now, so an owner that could not be set never sends anyone back to create it again.
    let problem: string | undefined
    if (owner.kind !== "later") {
      try {
        await setFirstOwner.mutateAsync({ tenantId: tenant.tenant_id, ...(owner.kind === "invite" ? { email: owner.email.trim() } : { userId: owner.userId }) })
      } catch (error) {
        problem = t("tenants.wizard.done.ownerProblem", { reason: parseError(error).message })
      }
    }
    setCreated({ tenant, problem })
  }

  const next = async () => {
    if (step === 1) return create()
    if (await trigger(undefined, { shouldFocus: true })) setStep(1)
  }

  const doneText = !created || created.problem || owner.kind === "later"
    ? t("tenants.wizard.done.pending")
    : owner.kind === "invite" ? t("tenants.wizard.done.waiting", { email: owner.email.trim() }) : t("tenants.wizard.done.active")
  const texts = created
    ? { heading: t("tenants.wizard.done.title", { name: created.tenant.display_name }), description: doneText }
    : step === 0
      ? { heading: t("tenants.wizard.about.title"), description: t("tenants.wizard.about.description") }
      : { heading: t("tenants.wizard.owner.title"), description: t("tenants.wizard.owner.description") }

  return (
    <WizardPage
      title={t("tenants.wizard.title")}
      backLabel={navState?.backLabel ?? t("tenants.details.back")}
      onLeave={() => navigate(backTo)}
      steps={[t("tenants.wizard.steps.about"), t("tenants.wizard.steps.owner")]}
      current={step}
      {...texts}
      onPrevious={step > 0 ? () => setStep(0) : undefined}
      onNext={next}
      nextLabel={step === 1 ? (owner.kind === "invite" ? t("tenants.wizard.createInvite") : t("tenants.wizard.create")) : undefined}
      isBusy={isBusy}
      isNextDisabled={isControlled}
      isDirty={!created && isDirty}
      doneFooter={created && (
        <>
          <Button type="button" variant="link" className="px-0" onClick={onAgain}>{t("tenants.wizard.done.again")}</Button>
          <Button type="button" onClick={() => navigate(`/tenants/${created.tenant.tenant_id}`)}>{t("tenants.wizard.done.open")}</Button>
        </>
      )}
    >
      {isControlled && (
        <Alert>
          <TriangleAlert className="size-4" />
          <AlertDescription>{t("tenants.form.controlledWarning")}</AlertDescription>
        </Alert>
      )}
      {created ? (
        <>
          {created.problem && (
            <Alert variant="destructive" role="alert">
              <TriangleAlert className="size-4" />
              <AlertDescription>{created.problem}</AlertDescription>
            </Alert>
          )}
          <div className="grid gap-4.5 sm:grid-cols-2">
            <Address label={t("tenants.wizard.done.console")} url={created.tenant.console_url} />
            <Address label={t("tenants.wizard.done.signIn")} url={created.tenant.identity_url} />
          </div>
        </>
      ) : step === 0 ? (
        <div className="grid items-start gap-x-4.5 gap-y-5.5 sm:grid-cols-2">
          <FormInputField
            label={t("tenants.form.fields.displayName")}
            placeholder={t("tenants.form.fields.displayNamePlaceholder")}
            error={errors.display_name?.message}
            disabled={isBusy || isControlled}
            required
            {...register("display_name", {
              onChange: (event: { target: { value: string } }) => {
                if (!isOwnName) setValue("name", nameFromDisplayName(event.target.value), { shouldDirty: true, shouldValidate: Boolean(errors.name) })
              },
            })}
          />
          <FormSlugField
            label={t("tenants.form.fields.name")}
            description={t("tenants.wizard.about.nameDescription")}
            error={errors.name?.message}
            disabled={isBusy || isControlled}
            required
            {...register("name", { onChange: () => setIsOwnName(true) })}
          />
          <FormTextareaField
            label={t("tenants.header.description")}
            placeholder={t("tenants.form.fields.descriptionPlaceholder")}
            rows={3}
            containerClassName="sm:col-span-2"
            error={errors.description?.message}
            disabled={isBusy || isControlled}
            required
            {...register("description")}
          />
        </div>
      ) : (
        <FirstOwnerFields value={owner} onChange={(value) => { setOwner(value); setOwnerError(undefined) }} error={ownerError} disabled={isBusy} />
      )}
    </WizardPage>
  )
}

function Address({ label, url }: { label: string; url?: string | null }) {
  if (!url) return null
  return (
    <div className="space-y-1.5">
      <Label>{label}</Label>
      <CopyableCode value={url} label={label} variant="block" />
    </div>
  )
}
