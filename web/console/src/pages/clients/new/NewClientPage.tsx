import { useState } from "react"
import { FormProvider } from "react-hook-form"
import { useTranslation } from "react-i18next"
import { useLocation, useNavigate } from "react-router-dom"
import { WizardPage, applyServerErrors } from "@/components/form"
import { useCreateClient, useReplaceClientUris, useSetClientLogo } from "@/hooks/useClients"
import { useTenant } from "@/hooks/useTenant"
import { useToast } from "@/hooks/useToast"
import type { ClientFormData } from "@/lib/validations"
import type { ClientCreateResponse, ClientType } from "@/services/api/clients/types"
import { CLIENT_FIELD_HINTS, CLIENT_FIELD_MAP, clientRequest, clientUris } from "../form/clientRequest"
import { getClientTypeCapability } from "../form/clientTypeConfig"
import { useClientForm } from "../form/useClientForm"
import { NewClientAbout } from "./NewClientAbout"
import { NewClientCheck } from "./NewClientCheck"
import { NewClientDone, NewClientDoneFooter } from "./NewClientDone"
import { NewClientAccess, NewClientSignIn } from "./NewClientSignIn"
import { NewClientType } from "./NewClientType"

const TYPE = 0
const ABOUT = 1
const SIGN_IN = 2
const CHECK = 3

/** The fields of each step. The last step checks them all. */
const STEP_FIELDS: Partial<Record<number, (keyof ClientFormData)[]>> = {
  [TYPE]: ["clientType"],
  [ABOUT]: ["name", "displayName", "domain", "logoUri"],
  [SIGN_IN]: ["redirectUris", "allowedLogoutUrls", "corsAllowedOrigins", "allowedScopes"],
}

/** Connects a new application step by step (UIX-389). Its edit page has every setting at once. */
export default function NewClientPage() {
  const [round, setRound] = useState(0)
  return <NewClientWizard key={round} onAgain={() => setRound(round + 1)} />
}

function NewClientWizard({ onAgain }: { onAgain: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const location = useLocation()
  const { currentTenant } = useTenant()
  const { showError, parseError } = useToast()
  const { form, metadata, isMetadataChanged, applyClientTypeDefaults, buildConfig } =
    useClientForm({ isEditing: false, clientData: undefined, clientConfigData: undefined })
  const createClient = useCreateClient()
  const replaceUris = useReplaceClientUris()
  const setLogo = useSetClientLogo()
  const [step, setStep] = useState(TYPE)
  const [opensAdvanced, setOpensAdvanced] = useState(false)
  const [created, setCreated] = useState<ClientCreateResponse | null>(null)
  /** The application exists, but this part of it was not saved. */
  const [notSaved, setNotSaved] = useState<string[]>([])

  const navState = location.state as { from?: string; backLabel?: string } | null
  const backTo = navState?.from ?? "/clients"
  const backLabel = navState?.backLabel ?? t("clients.details.backToClients")

  const type = form.watch("clientType") as ClientType
  const capability = getClientTypeCapability(type)
  const isBusy = createClient.isPending || replaceUris.isPending || setLogo.isPending

  const save = async () => {
    if (!currentTenant) return showError(t("clients.form.errors.noTenant"))
    const metadataProblem = metadata.saveError()
    if (metadataProblem || !(await form.trigger())) {
      const errors = form.formState.errors
      const place = [TYPE, ABOUT, SIGN_IN].find((index) => STEP_FIELDS[index]?.some((field) => errors[field]))
      if (place !== undefined) return setStep(place)
      setOpensAdvanced(true)
      const message = metadataProblem || Object.values(errors).map((error) => (error as { message?: string }).message).find(Boolean)
      return showError(message ?? t("clients.wizard.advancedProblem"))
    }

    const values = form.getValues()
    let result: ClientCreateResponse
    try {
      result = await createClient.mutateAsync(clientRequest(values, buildConfig(values, capability)))
    } catch (error) {
      applyServerErrors(parseError(error), form.setError, CLIENT_FIELD_MAP, CLIENT_FIELD_HINTS, "name")
      const place = STEP_FIELDS[ABOUT]!.some((field) => form.getFieldState(field).error) ? ABOUT : null
      if (place !== null) setStep(place)
      return showError(error)
    }

    // The application exists from here on, and its secret is shown only once: a
    // later write that fails is reported beside it, never instead of it (UIX-003).
    const problems: string[] = []
    const clientId = result.client.client_id
    const uris = clientUris(values, capability)
    if (Object.values(uris).some((list) => list.length > 0)) {
      try {
        await replaceUris.mutateAsync({ clientId, data: uris })
      } catch (error) {
        problems.push(t("clients.wizard.done.urisNotSaved", { reason: parseError(error).message }))
      }
    }
    if (values.logoUri.trim()) {
      try {
        await setLogo.mutateAsync({ clientId, logoUri: values.logoUri.trim() })
      } catch (error) {
        problems.push(t("clients.wizard.done.logoNotSaved", { reason: parseError(error).message }))
      }
    }
    setNotSaved(problems)
    setCreated(result)
  }

  const next = async () => {
    if (step === CHECK) return save()
    if (await form.trigger(STEP_FIELDS[step], { shouldFocus: true })) setStep(step + 1)
  }

  const typeName = t(`clients.wizard.types.${type}.title`)
  const texts = created
    ? { heading: t("clients.wizard.done.title", { name: created.client.display_name }), description: t(created.credentials?.client_secret ? "clients.wizard.done.descriptionSecret" : "clients.wizard.done.description") }
    : [
        { heading: t("clients.wizard.type.title"), description: t("clients.wizard.type.description") },
        { heading: t("clients.wizard.about.title"), description: capability.interactive ? t("clients.wizard.about.description") : t("clients.wizard.about.descriptionJob") },
        capability.interactive
          ? { heading: t("clients.wizard.signIn.title"), description: t("clients.wizard.signIn.description") }
          : { heading: t("clients.wizard.access.title"), description: t("clients.wizard.access.description") },
        { heading: t("clients.wizard.check.title"), description: t("clients.wizard.check.description", { type: typeName.toLowerCase() }) },
      ][step]

  return (
    <FormProvider {...form}>
      <WizardPage
        title={t("clients.wizard.title")}
        backLabel={backLabel}
        onLeave={() => navigate(backTo)}
        steps={[t("clients.wizard.steps.type"), t("clients.wizard.steps.about"), capability.interactive ? t("clients.wizard.steps.signIn") : t("clients.wizard.steps.access"), t("clients.wizard.steps.check")]}
        current={step}
        {...texts}
        onPrevious={step > TYPE ? () => setStep(step - 1) : undefined}
        onNext={next}
        nextLabel={step === CHECK ? t("clients.wizard.create") : undefined}
        isBusy={isBusy}
        isDirty={!created && (form.formState.isDirty || isMetadataChanged)}
        doneFooter={created && (
          <NewClientDoneFooter
            name={created.client.display_name}
            onAgain={onAgain}
            onOpen={() => {
              // Drops the plaintext secret from the mutation cache.
              createClient.reset()
              navigate(`/clients/${created.client.client_id}`)
            }}
          />
        )}
      >
        {created ? (
          <NewClientDone created={created} notSaved={notSaved} redirectUri={form.getValues("redirectUris")[0]?.uri.trim()} />
        ) : step === TYPE ? (
          <NewClientType onChange={applyClientTypeDefaults} />
        ) : step === ABOUT ? (
          <NewClientAbout isInteractive={capability.interactive} disabled={isBusy} />
        ) : step === SIGN_IN ? (
          capability.interactive ? <NewClientSignIn capability={capability} disabled={isBusy} /> : <NewClientAccess disabled={isBusy} />
        ) : (
          <NewClientCheck typeName={typeName} capability={capability} metadata={metadata} opensAdvanced={opensAdvanced} disabled={isBusy} onChange={setStep} />
        )}
      </WizardPage>
    </FormProvider>
  )
}
