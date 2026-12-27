import { useEffect, useState } from "react"
import { Link } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { ArrowLeft, CheckCircle2 } from "lucide-react"
import { Button, Card, CardContent, CardDescription, CardHeader, CardTitle } from "@maintainerd/maintainerd-ui"
import { FormInputField } from "@/components/form"
import AccountLayout from "@/components/layout/AccountLayout"
import { useToast } from "@/hooks/useToast"
import { useMutateOnce } from "@maintainerd/auth-platform/hooks/useSubmitOnce"
import { useAuth } from "@/hooks/useAuth"
import { useSendPhoneVerification, useVerifyPhone } from "@/hooks/useAccount"

/**
 * Self-service phone verification. The user sends a one-time code to their phone
 * (POST /account/phone/send-verification) and enters it (POST /account/phone/verify),
 * which sets `phone_verified = true` on their account. Opened from the security page.
 */
export default function VerifyPhonePage() {
  const { t } = useTranslation()
  const { showSuccess } = useToast()
  const [phone, setPhone] = useState("")
  const [phoneError, setPhoneError] = useState<string>()
  const [code, setCode] = useState("")
  const [codeSent, setCodeSent] = useState(false)

  // The signed-in account lives in one place, the auth store (UIX-110).
  const { account, refreshAccount } = useAuth()

  // Pre-fill the phone field from the account.
  useEffect(() => {
    if (account?.phone) setPhone(account.phone)
  }, [account?.phone])

  const sendMut = useSendPhoneVerification({
    onSuccess: () => {
      setCodeSent(true)
      showSuccess(t("mfa.phone.codeSent"))
    },
    // Send and verify errors show on their field, not as toasts (UIX-111).
  })

  const verifyMut = useVerifyPhone({
    onSuccess: () => {
      showSuccess(t("mfa.phone.verified"))
      setCodeSent(false)
      setCode("")
      setChanging(false)
      void refreshAccount()
    },
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const send = useMutateOnce(sendMut.mutateAsync)
  const verify = useMutateOnce(verifyMut.mutateAsync)

  // A verified number shows as such until the user asks to change it.
  const [changing, setChanging] = useState(false)
  const verified = account?.phone_verified === true && !changing

  const startOver = () => {
    setCodeSent(false)
    setCode("")
    sendMut.reset()
    verifyMut.reset()
  }

  const submit = () => {
    if (codeSent) {
      if (code) void verify({ phone, code })
      return
    }
    // Without the country code no provider can deliver it (AUN-033).
    if (phone.trim().startsWith("+")) void send(phone.trim())
    else if (phone.trim()) setPhoneError(t("mfa.sms.countryCode"))
  }

  return (
    <AccountLayout title={t("account.security.title")}>
      <Link
        to="/account/security"
        className="mb-6 inline-flex items-center gap-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground"
      >
        <ArrowLeft className="size-4" /> {t("account.security.back")}
      </Link>
      <Card>
        <CardHeader>
          <CardTitle role="heading" aria-level={2} className="text-base">{t("mfa.phone.phoneLabel")}</CardTitle>
          <CardDescription>
            {verified ? t("mfa.phone.verifiedDescription") : codeSent ? t("mfa.phone.enterCode") : t("mfa.phone.description")}
          </CardDescription>
        </CardHeader>
        {verified ? (
          <CardContent className="flex flex-col items-start gap-4 sm:flex-row sm:items-center sm:justify-between">
            <p className="flex items-center gap-3 font-medium" role="status">
              <CheckCircle2 className="size-5 text-success-text" aria-hidden="true" />
              {account?.phone}
            </p>
            <Button variant="outline" onClick={() => { setChanging(true); setPhone("") }}>{t("mfa.phone.change")}</Button>
          </CardContent>
        ) : (
          <CardContent>
            {/* A form, so that Enter sends it. */}
            <form
              noValidate
              className="space-y-4"
              onSubmit={(e) => { e.preventDefault(); submit() }}
            >
            <FormInputField
              id="phone"
              label={t("mfa.phone.phoneLabel")}
              type="tel"
              inputMode="tel"
              autoComplete="tel"
              value={phone}
              error={phoneError ?? sendMut.error?.message}
              onChange={(e) => { setPhone(e.target.value); setPhoneError(undefined) }}
              placeholder="+15551234567"
              disabled={codeSent || sendMut.isPending}
            />

            {codeSent && (
              <FormInputField
                id="code"
                label={t("mfa.phone.codeLabel")}
                inputMode="numeric"
                autoComplete="one-time-code"
                value={code}
                error={verifyMut.error?.message}
                onChange={(e) => setCode(e.target.value)}
                placeholder="123456"
              />
            )}

            <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
              {codeSent ? (
                <>
                  <Button type="button" variant="ghost" onClick={startOver}>{t("mfa.phone.otherNumber")}</Button>
                  <Button type="button" variant="outline" onClick={() => void send(phone)} disabled={sendMut.isPending}>
                    {t("mfa.phone.resend")}
                  </Button>
                  <Button type="submit" disabled={verifyMut.isPending || !code}>
                    {verifyMut.isPending ? t("mfa.phone.verifying") : t("common.actions.verify")}
                  </Button>
                </>
              ) : (
                <Button
                  type="submit"
                  disabled={sendMut.isPending || !phone}
                >
                  {sendMut.isPending ? t("mfa.phone.sending") : t("mfa.phone.send")}
                </Button>
              )}
            </div>
            </form>
          </CardContent>
        )}
      </Card>
    </AccountLayout>
  )
}
