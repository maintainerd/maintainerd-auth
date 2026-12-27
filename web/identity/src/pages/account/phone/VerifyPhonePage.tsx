import { useEffect, useState } from "react"
import { Link } from "react-router-dom"
import { useTranslation } from "react-i18next"
import { Phone, ArrowLeft, CheckCircle2 } from "lucide-react"
import { Button, Card, CardContent, CardHeader, CardTitle } from "@maintainerd/maintainerd-ui"
import { FormInputField } from "@/components/form"
import AccountLayout from "@/components/layout/AccountLayout"
import { useToast } from "@/hooks/useToast"
import { useMutateOnce } from "@maintainerd/auth-platform/hooks/useSubmitOnce"
import { useAuth } from "@/hooks/useAuth"
import { useSendPhoneVerification, useVerifyPhone } from "@/hooks/useAccount"

/**
 * Self-service phone verification. The user sends a one-time code to their phone
 * (POST /account/phone/send-verification) and enters it (POST /account/phone/verify),
 * which sets `phone_verified = true` on their account.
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
      void refreshAccount()
    },
  })

  // A second click while a request is in flight is ignored (UIX-306).
  const send = useMutateOnce(sendMut.mutateAsync)
  const verify = useMutateOnce(verifyMut.mutateAsync)

  const alreadyVerified = account?.phone_verified === true

  return (
    <AccountLayout>
      <div className="container mx-auto max-w-md py-12 px-4">
        <Link
          to="/login-success"
          className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground mb-6"
        >
          <ArrowLeft className="h-3 w-3" /> {t("common.actions.back")}
        </Link>

        <div className="mb-6">
          <h1 className="text-2xl font-bold flex items-center gap-2">
            <Phone className="h-6 w-6" /> {t("loginPages.phone-verification-send.title")}
          </h1>
          <p className="text-muted-foreground mt-1">
            {t("loginPages.phone-verification-send.subtitle")}
          </p>
        </div>

        {alreadyVerified ? (
          <Card className="border-success/30">
            <CardContent className="flex items-center gap-3 py-6" role="status">
              <CheckCircle2 className="h-6 w-6 text-success-text" />
              <div>
                <p className="font-medium">{t("loginPages.phone-verification-verified.title")}</p>
                <p className="text-sm text-muted-foreground">{account?.phone}</p>
              </div>
            </CardContent>
          </Card>
        ) : (
          <Card>
            <CardHeader>
              <CardTitle className="text-base">
                {codeSent ? t("mfa.phone.enterCode") : t("mfa.phone.sendCode")}
              </CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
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

              {!codeSent ? (
                <Button
                  className="w-full"
                  onClick={() => {
                    // Without the country code no provider can deliver it (AUN-033).
                    if (phone.trim().startsWith("+")) void send(phone.trim())
                    else setPhoneError(t("mfa.sms.countryCode"))
                  }}
                  disabled={sendMut.isPending || !phone}
                >
                  {sendMut.isPending ? t("mfa.phone.sending") : t("mfa.phone.send")}
                </Button>
              ) : (
                <>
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
                  <div className="flex gap-2">
                    <Button
                      className="flex-1"
                      onClick={() => void verify({ phone, code })}
                      disabled={verifyMut.isPending || !code}
                    >
                      {verifyMut.isPending ? t("mfa.phone.verifying") : t("common.actions.verify")}
                    </Button>
                    <Button
                      variant="outline"
                      onClick={() => void send(phone)}
                      disabled={sendMut.isPending}
                    >
                      {t("mfa.phone.resend")}
                    </Button>
                  </div>
                </>
              )}
            </CardContent>
          </Card>
        )}
      </div>
    </AccountLayout>
  )
}
