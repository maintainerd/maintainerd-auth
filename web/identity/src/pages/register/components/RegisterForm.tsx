import { useMemo, useState } from "react"
import { useForm, type Resolver } from "react-hook-form"
import { yupResolver } from "@hookform/resolvers/yup"
import { useNavigate, Link, useSearchParams } from "react-router-dom"
import { AlertCircle, TriangleAlert } from "lucide-react"
import { FormSubmitButton, FormInputField, FormPasswordField, FormConsentCheckbox, applyServerErrors } from "@/components/form"
import { FormEmailField, FormPasswordFieldWithPolicy, FormPhoneField } from "@/components/inputs"
import { FieldGroup } from "@/components/ui/field"
import { buildRegisterSchema, type RegisterFormData } from "@/lib/validations"
import { useAuth } from "@/hooks/useAuth"
import { useTenant } from "@/hooks/useTenant"
import { useToast } from "@/hooks/useToast"
import { getRequestId } from "@/utils/oauthRedirect"
import { finishAuthStep } from "@/utils/oauthContinuation"
import { useRegistrationContext } from "@/hooks/useRegistrationContext"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"

// screen_hint=signup is what sent the user here, so forwarding it to /login makes
// the login page bounce straight back — a redirect loop with no way to reach the
// sign-in form. Everything else (client_id, request_id, registration_flow) must
// survive.
function withoutScreenHint(params: URLSearchParams): string {
  const next = new URLSearchParams(params)
  next.delete("screen_hint")
  return next.toString()
}

const RegisterForm = () => {
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { register: registerUser, refreshAccount } = useAuth()
  const { getCurrentTenant } = useTenant()
  const { showSuccess, parseError } = useToast()
  const [registerError, setRegisterError] = useState<string | null>(null)

  // What this flow's link requires the form to collect. `none` when the link
  // names no flow (ordinary self-service signup).
  const registrationContext = useRegistrationContext()
  const requiredFields =
    registrationContext.status === "ready" ? registrationContext.context.required_fields : []
  const needsFullname = requiredFields.includes("fullname")
  const needsPhone = requiredFields.includes("phone")

  // Password rules follow the tenant policy; the extra fields follow the flow.
  const passwordConfig = getCurrentTenant()?.password_config
  const registerSchema = useMemo(
    () => buildRegisterSchema(passwordConfig, { fullname: needsFullname, phone: needsPhone }),
    [passwordConfig, needsFullname, needsPhone],
  )

  const {
    register,
    handleSubmit,
    watch,
    setError,
    formState: { errors, isSubmitting }
  } = useForm<RegisterFormData>({
    resolver: yupResolver(registerSchema) as Resolver<RegisterFormData>,
    defaultValues: {
      fullname: "",
      phone: "",
      email: "",
      password: "",
      confirmPassword: "",
      acceptTerms: false
    },
    mode: 'onSubmit',
    reValidateMode: 'onSubmit'
  })

  const onSubmit = async (data: RegisterFormData) => {
    setRegisterError(null)
    try {
      const requestId = getRequestId(searchParams)
      const { data: registered } = await registerUser({
        email: data.email,
        password: data.password,
        fullname: data.fullname,
        phone: data.phone,
      })

      sessionStorage.setItem('register_email', data.email)
      // Pre-fill the profile step from the name already collected here.
      if (data.fullname?.trim()) sessionStorage.setItem('register_fullname', data.fullname.trim())
      showSuccess('Account created successfully!')

      // The tenant requires a verified email: no session was issued, so verify
      // the address first and then sign in (the same route login uses).
      if (registered?.email_verification_required) {
        navigate({ pathname: '/email-verification', search: searchParams.toString() }, { replace: true })
        return
      }

      // Registration issues an httpOnly session cookie, so sync the auth state
      // and apply the single shared continuation rule: route to the next required
      // detour (email verification → profile) threading the request_id handle, or
      // resume the pending OAuth authorize once the account is fully registered.
      const account = await refreshAccount()
      finishAuthStep({
        returnTo: searchParams.get('return_to'),
        account,
        tenant: getCurrentTenant(),
        requestId,
        navigate,
      })
    } catch (error: unknown) {
      // registerAsync rejects with a plain { message, status, responseData }
      // object; parseError reads it structurally. Validation details and a
      // password-policy refusal go on their fields; anything else shows above
      // the form (UIX-104, UIX-113).
      const parsed = parseError(error)
      // Only fields this form renders, or the message would vanish.
      const shown: Array<"password" | "email" | "phone" | "fullname"> = ["password", "email"]
      if (needsPhone) shown.push("phone")
      if (needsFullname) shown.push("fullname")
      const placed = applyServerErrors(
        parsed,
        setError,
        Object.fromEntries(shown.map((f) => [f, f])),
        shown.map((f) => [f, f] as const),
      )
      setRegisterError(placed ? null : parsed.message || "Registration failed. Please try again.")
    }
  }

  if (registrationContext.status === "invalid") {
    return (
      <div className="flex flex-col gap-6 text-center">
        <div className="flex flex-col items-center gap-2">
          <TriangleAlert className="size-8 text-destructive" />
          <h1 className="text-2xl font-semibold tracking-tight">This sign-up link is no longer valid</h1>
          <p className="text-sm text-muted-foreground">
            It may have been renamed, deactivated, or replaced. Ask whoever sent it for an up-to-date
            link.
          </p>
        </div>
        <Button asChild variant="outline">
          <Link to={{ pathname: "/login", search: withoutScreenHint(searchParams) }}>Sign in instead</Link>
        </Button>
      </div>
    )
  }

  if (registrationContext.status === "loading") {
    return (
      <div className="flex flex-col gap-4" aria-busy="true">
        <Skeleton className="h-8" />
        <Skeleton className="h-10" />
        <Skeleton className="h-10" />
        <Skeleton className="h-10" />
      </div>
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-col items-center gap-1 text-center">
        <h1 className="text-2xl font-semibold tracking-tight">Create your account</h1>
        <p className="text-sm text-muted-foreground">
          Sign up to get started.
        </p>
      </div>

      {registrationContext.status === "unavailable" && (
        <div
          role="alert"
          className="flex items-start gap-2.5 rounded-lg border border-warning/30 bg-warning-subtle p-3 text-sm"
        >
          <TriangleAlert className="mt-0.5 size-4 shrink-0" />
          <span className="flex-1">
            We could not confirm this sign-up link&apos;s requirements. You can continue — anything
            still missing will be flagged when you submit.
          </span>
          <Button type="button" variant="outline" size="sm" onClick={registrationContext.retry}>
            Retry
          </Button>
        </div>
      )}

      <form onSubmit={handleSubmit(onSubmit)}>
        <FieldGroup>
          {registerError && (
            <div
              role="alert"
              className="flex items-start gap-2.5 rounded-lg border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive"
            >
              <AlertCircle className="mt-0.5 size-4 shrink-0" />
              <span>{registerError}</span>
            </div>
          )}
          {needsFullname && (
            <FormInputField
              label="Full name"
              type="text"
              placeholder="Your full name"
              autoComplete="name"
              disabled={isSubmitting}
              error={errors.fullname?.message}
              required
              {...register("fullname")}
            />
          )}
          {needsPhone && (
            <FormPhoneField
              label="Phone"
              placeholder="+1 212 555 1234"
              disabled={isSubmitting}
              error={errors.phone?.message}
              required
              {...register("phone")}
            />
          )}
          <FormEmailField
            label="Email"
            placeholder="you@company.com"
            disabled={isSubmitting}
            error={errors.email?.message}
            required
            {...register("email")}
          />
          <FormPasswordFieldWithPolicy
            label="Password"
            placeholder="Enter a strong password"
            autoComplete="new-password"
            disabled={isSubmitting}
            error={errors.password?.message}
            passwordConfig={passwordConfig}
            identity={{ email: watch("email") }}
            required
            {...register("password")}
          />
          <FormPasswordField
            label="Confirm password"
            placeholder="Re-enter your password"
            autoComplete="new-password"
            disabled={isSubmitting}
            error={errors.confirmPassword?.message}
            required
            {...register("confirmPassword")}
          />
          <FormConsentCheckbox
            error={errors.acceptTerms?.message}
            termsUrl={getCurrentTenant()?.branding?.terms_of_service_url}
            privacyUrl={getCurrentTenant()?.branding?.privacy_policy_url}
            {...register("acceptTerms")}
          />
          <FormSubmitButton
            isSubmitting={isSubmitting}
            submitText="Create account"
            submittingText="Creating account…"
            className="mt-1 w-full"
          />
        </FieldGroup>
      </form>

      <div className="text-center text-sm text-muted-foreground">
        Already have an account?{" "}
        <Link to={{ pathname: "/login", search: withoutScreenHint(searchParams) }} className="font-medium text-primary underline-offset-4 hover:underline">
          Sign in
        </Link>
      </div>
    </div>
  )
}

export default RegisterForm;
