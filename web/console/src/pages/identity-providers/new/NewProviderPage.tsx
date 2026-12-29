import { useState } from "react"
import { ExternalLink, TriangleAlert } from "lucide-react"
import { FormProvider } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { useLocation, useNavigate } from "react-router-dom"
import { Alert, AlertDescription, Button } from "@maintainerd/maintainerd-ui"
import { WizardPage, applyServerErrors, hintsFromFieldMap } from "@/components/form"
import { PROVIDER_LABELS } from "@/components/provider-config"
import { useAddClientIdentityProvider, useClient, useClients, useClientUris } from "@/hooks/useClients"
import { useCreateIdentityProvider, useUpdateIdentityProvider } from "@/hooks/useIdentityProviders"
import { useTenant } from "@/hooks/useTenant"
import { useToast } from "@/hooks/useToast"
import { API_CONFIG } from "@/services/api/config"
import type { IdentityProviderResponse, IdentityProviderStatus } from "@/services/api/identity-providers/types"
import { BACKEND_FIELD_MAP, ISSUER_CONFLICT_HINTS, useProviderForm } from "../form/useProviderForm"
import { NewProviderChoice } from "./NewProviderChoice"
import { NewProviderConnect } from "./NewProviderConnect"
import { NewProviderTest } from "./NewProviderTest"
import { NewProviderUse } from "./NewProviderUse"
import { signInAddress } from "./signInAddress"

const PROVIDER = 0
const CONNECT = 1
const USE = 2
const TEST = 3
const MAX_NAME_TRIES = 9

/**
 * Connects a new identity provider step by step (UIX-389). Our address in the
 * provider's own settings holds an id that the server makes, so the provider is
 * saved after the first step. It stays off until the last one: nobody sees its
 * button while it is half set up.
 */
export default function NewProviderPage() {
  const [round, setRound] = useState(0)
  return <NewProviderWizard key={round} onAgain={() => setRound(round + 1)} />
}

function NewProviderWizard({ onAgain }: { onAgain: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { currentTenant, identityUrl } = useTenant()
  const { showError, parseError } = useToast()
  // "active" is what it will be: the form asks for everything a working one needs.
  const provider = useProviderForm(undefined, { provider: "google", status: "active" })
  const { form, providerConfig, selectedProvider, showConnection, canTestConnection, buildRequest } = provider
  const createProvider = useCreateIdentityProvider()
  const updateProvider = useUpdateIdentityProvider()
  const linkClient = useAddClientIdentityProvider()
  const { data: clientsData } = useClients({ page: 1, limit: 100, sort_by: "display_name", sort_order: "asc" })
  const [step, setStep] = useState(PROVIDER)
  const [draft, setDraft] = useState<IdentityProviderResponse | null>(null)
  const [opensMore, setOpensMore] = useState(false)
  const [picked, setPicked] = useState<string[]>([])
  const [linked, setLinked] = useState<{ count: number; problems: string[] } | null>(null)

  // Its public id, for the address of its sign-in page.
  const firstAppId = linked && linked.count > 0 ? picked[0] : ""
  const { data: firstApp } = useClient(firstAppId)
  const { data: firstAppUris, isLoading: isLoadingUris } = useClientUris(firstAppId)

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? "/providers/identity"
  const label = PROVIDER_LABELS[selectedProvider] ?? selectedProvider
  const isBusy = createProvider.isPending || updateProvider.isPending || linkClient.isPending

  /** Saves what is there. Everything saved so far is no longer something to lose. */
  const save = async (status: IdentityProviderStatus) => {
    const values = form.getValues()
    await updateProvider.mutateAsync({ identityProviderId: draft!.identity_provider_id, data: { ...buildRequest(values), status } })
    form.reset(values, { keepValues: true })
  }

  const showProblem = (error: unknown) => {
    const parsed = parseError(error)
    applyServerErrors(parsed, form.setError, BACKEND_FIELD_MAP, parsed.isConflict ? ISSUER_CONFLICT_HINTS : hintsFromFieldMap(BACKEND_FIELD_MAP), "name")
    setOpensMore(true)
    showError(error)
  }

  /** Makes the provider, switched off, under the first free name: google, google-2, … */
  const makeDraft = async () => {
    if (!currentTenant) return showError(t("identityProviders.form.errors.noTenant"))
    if (draft?.provider === selectedProvider) return setStep(CONNECT)
    form.setValue("displayName", label)
    form.setValue("clientId", "")
    form.setValue("clientSecret", "")
    form.clearErrors()
    for (let attempt = 1; ; attempt++) {
      const name = attempt === 1 ? selectedProvider : `${selectedProvider}-${attempt}`
      form.setValue("name", name)
      // The address of the provider follows with its keys, where a problem with it can be shown.
      const data = { ...buildRequest(form.getValues()), issuer: null, status: "inactive" as const }
      try {
        const made = draft
          ? await updateProvider.mutateAsync({ identityProviderId: draft.identity_provider_id, data })
          : await createProvider.mutateAsync(data)
        setDraft(made)
        form.reset(form.getValues(), { keepValues: true })
        return setStep(CONNECT)
      } catch (error) {
        if (!parseError(error).isConflict || attempt >= MAX_NAME_TRIES) return showError(error)
      }
    }
  }

  const connect = async () => {
    const isValid = await form.trigger(["issuer", "clientId", "clientSecret", "name", "displayName", "allowTokenFederation", "allowTokenExchange", "allowedAudiences"], { shouldFocus: true })
    const lacksSecret = showConnection && !(form.getValues("clientSecret") ?? "").trim()
    if (lacksSecret) form.setError("clientSecret", { type: "manual", message: t("identityProviders.form.errors.clientSecretRequired") })
    const isConfigValid = providerConfig.validate("active")
    const { issuer, name, displayName, allowedAudiences } = form.formState.errors
    if (!isConfigValid || issuer || name || displayName || allowedAudiences) setOpensMore(true)
    if (!isValid || lacksSecret || !isConfigValid) return
    try {
      await save("inactive")
      setStep(USE)
    } catch (error) {
      showProblem(error)
    }
  }

  const use = async () => {
    if (!(await form.trigger("emailDomains", { shouldFocus: true }))) return
    try {
      await save("inactive")
      setStep(TEST)
    } catch (error) {
      showError(error)
    }
  }

  const turnOn = async () => {
    try {
      await save("active")
    } catch (error) {
      setStep(CONNECT)
      return showProblem(error)
    }
    const problems: string[] = []
    for (const clientId of picked) {
      try {
        await linkClient.mutateAsync({ clientId, data: { identity_provider_id: draft!.identity_provider_id, is_default: false, enabled: true, display_order: 0 } })
      } catch (error) {
        const name = clientsData?.rows.find(({ client_id }) => client_id === clientId)?.display_name ?? clientId
        problems.push(t("identityProviders.wizard.done.notLinked", { name, reason: parseError(error).message }))
      }
    }
    setLinked({ count: picked.length - problems.length, problems })
  }

  const steps = [
    { heading: t("identityProviders.wizard.provider.title"), description: t("identityProviders.wizard.provider.description"), next: makeDraft },
    { heading: t("identityProviders.wizard.connect.title", { provider: label }), description: selectedProvider === "saml" ? t("identityProviders.wizard.connect.descriptionSaml") : t("identityProviders.wizard.connect.description", { provider: label }), next: connect },
    { heading: t("identityProviders.wizard.use.title"), description: t("identityProviders.wizard.use.description", { provider: label }), next: use },
    { heading: t("identityProviders.wizard.test.title"), description: t("identityProviders.wizard.test.description"), next: turnOn },
  ]
  const { next, ...texts } = steps[step]

  return (
    <FormProvider {...form}>
      <WizardPage
        title={t("identityProviders.wizard.title")}
        backLabel={navState?.backLabel ?? t("identityProviders.details.back")}
        onLeave={() => navigate(backTo)}
        steps={[t("identityProviders.wizard.steps.provider"), t("identityProviders.wizard.steps.connect"), t("identityProviders.wizard.steps.use"), t("identityProviders.wizard.steps.test")]}
        current={step}
        {...(linked ? { heading: t("identityProviders.wizard.done.title", { provider: label }), description: t("identityProviders.wizard.done.description", { count: linked.count }) } : texts)}
        onPrevious={step > PROVIDER ? () => setStep(step - 1) : undefined}
        onNext={next}
        nextLabel={step === TEST ? t("identityProviders.wizard.test.turnOn") : undefined}
        isBusy={isBusy}
        isDirty={draft !== null && !linked && form.formState.isDirty}
        doneFooter={linked && (
          <>
            <Button type="button" variant="link" className="px-0" onClick={onAgain}>{t("identityProviders.wizard.done.again")}</Button>
            <Button type="button" onClick={() => navigate(`/providers/identity/${draft!.identity_provider_id}`)}>{t("identityProviders.wizard.done.open", { name: label })}</Button>
          </>
        )}
      >
        {linked ? (
          <>
            {linked.problems.map((problem) => (
              <Alert key={problem} variant="destructive" role="alert">
                <TriangleAlert className="size-4" />
                <AlertDescription>{problem}</AlertDescription>
              </Alert>
            ))}
            {firstApp?.identifier && !isLoadingUris && (
              <Button asChild variant="outline" className="w-fit gap-2">
                <a href={signInAddress(identityUrl || API_CONFIG.IDENTITY_BASE_URL, firstApp.identifier, firstAppUris?.uris.find(({ type }) => type === "redirect_uri")?.uri)} target="_blank" rel="noreferrer">
                  <ExternalLink className="size-4" />
                  {t("identityProviders.wizard.done.trySignIn")}
                </a>
              </Button>
            )}
          </>
        ) : step === PROVIDER || !draft ? (
          <NewProviderChoice disabled={isBusy} />
        ) : step === CONNECT ? (
          <NewProviderConnect draft={draft} label={label} provider={provider} disabled={isBusy} opensMore={opensMore} />
        ) : step === USE ? (
          <NewProviderUse label={label} provider={provider} picked={picked} onPick={setPicked} disabled={isBusy} />
        ) : (
          <NewProviderTest label={label} canTest={canTestConnection} />
        )}
      </WizardPage>
    </FormProvider>
  )
}
