import { Link, useSearchParams } from 'react-router-dom'
import { useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { useMutation, useQuery } from '@tanstack/react-query'
import { Link2, CheckCircle2, AlertCircle, ArrowLeft } from 'lucide-react'
import { Button } from '@maintainerd/maintainerd-ui'
import LoginLayout from '@/components/layout/LoginLayout'
import { fetchAccountLink, confirmAccountLink, resumeBrokerSession } from '@/services/api/auth'
import { useAuth } from '@/hooks/useAuth'
import { StatusMessage } from '@/components/feedback/StatusMessage'
import { useFlowLink } from '@/utils/flowContext'

export default function AccountLinkPage() {
  const { t } = useTranslation()
  const [searchParams] = useSearchParams()
  const flowTo = useFlowLink()
  const token = searchParams.get('token') ?? ''
  const brokerSession = searchParams.get('broker_session') ?? ''

  const [done, setDone] = useState(false)
  const [errorMsg, setErrorMsg] = useState('')

  // The signed-in account lives in one place, the auth store (UIX-110).
  const { account } = useAuth()

  // The upstream identity is read over a call bound to this browser, never
  // from the URL (IDP-003). It fails in any other browser.
  const { data: link, isError: linkError } = useQuery({
    queryKey: ['account-link', token],
    queryFn: () => fetchAccountLink(token),
    enabled: !!token,
    retry: false,
  })
  const provider = link?.provider ?? ''
  const email = link?.email ?? ''

  const linkMutation = useMutation({
    mutationFn: async () => {
      await confirmAccountLink(token)
      const result = await resumeBrokerSession({
        broker_session_id: brokerSession,
        account_link_token: token,
      })
      return result
    },
    onSuccess: (result) => {
      setDone(true)
      // Small delay so user sees success state
      setTimeout(() => {
        window.location.href = result.redirect_url
      }, 1500)
    },
    // Shown inline above the button, not also as a toast (UIX-111).
    onError: (error: unknown) => {
      setErrorMsg(error instanceof Error ? error.message : t('login.accountLink.linkFailed'))
    },
  })

  if (!token || !brokerSession || linkError) {
    return (
      <LoginLayout>
        <StatusMessage
          icon={AlertCircle}
          tone="danger"
          title={t('login.accountLink.invalidTitle')}
          description={t('login.accountLink.invalidDescription')}
        >
          <Button variant="outline" asChild>
            <Link to={flowTo('/login')}>
              <ArrowLeft className="h-4 w-4 mr-2" />{t('common.actions.backToSignIn')}
            </Link>
          </Button>
        </StatusMessage>
      </LoginLayout>
    )
  }

  const providerLabel = provider
    ? provider.charAt(0).toUpperCase() + provider.slice(1)
    : t('login.accountLink.genericProvider')

  if (done) {
    return (
      <LoginLayout>
        <StatusMessage icon={CheckCircle2} tone="success" title={t('login.accountLink.linkedTitle')} description={t('login.accountLink.linkedDescription')} />
      </LoginLayout>
    )
  }

  return (
    <LoginLayout>
      <div className="max-w-md mx-auto pt-12 px-4">
        <div className="flex justify-center mb-6">
          <div className="flex size-14 items-center justify-center rounded-xl bg-primary/10 text-primary">
            <Link2 className="h-7 w-7" />
          </div>
        </div>
        <h1 className="text-2xl font-bold text-center mb-2">
          {t('login.accountLink.title', { provider: providerLabel })}
        </h1>
        <p className="text-center text-muted-foreground mb-8">
          <Trans
            i18nKey="login.accountLink.description"
            values={{
              provider: providerLabel,
              hasDisplayName: link?.display_name ? 'yes' : 'no',
              displayName: link?.display_name ?? '',
              hasEmail: email ? 'yes' : 'no',
              email: email,
            }}
            components={{
              provider: <span className="font-medium text-foreground" />,
              displayName: <span className="font-medium text-foreground" />,
              email: <span className="font-medium text-foreground" />,
            }}
          />
        </p>

        {!account ? (
          <div className="space-y-4">
            <p className="text-center text-sm text-muted-foreground">
              {t('login.accountLink.signInRequired')}
            </p>
            <Button className="w-full" asChild>
              <a
                href={`/login?return_to=${encodeURIComponent(
                  window.location.pathname + window.location.search,
                )}`}
              >
                {t('login.accountLink.signInToContinue')}
              </a>
            </Button>
            <div className="text-center">
              <Link to={flowTo('/login')} className="text-sm text-muted-foreground hover:text-foreground">
                <ArrowLeft className="h-3 w-3 inline mr-1" />{t('common.actions.backToSignIn')}
              </Link>
            </div>
          </div>
        ) : (
          <div className="space-y-4">
            {errorMsg && (
              <div role="alert" className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm text-destructive">
                <AlertCircle className="h-4 w-4 mt-0.5 shrink-0" />
                <span>{errorMsg}</span>
              </div>
            )}
            <Button
              className="w-full"
              onClick={() => linkMutation.mutate()}
              disabled={linkMutation.isPending}
            >
              {linkMutation.isPending ? t('login.accountLink.linking') : t('login.accountLink.linkButton', { provider: providerLabel })}
            </Button>
            <div className="text-center">
              <Link to={flowTo('/login')} className="text-sm text-muted-foreground hover:text-foreground">
                <ArrowLeft className="h-3 w-3 inline mr-1" />{t('common.actions.cancel')}
              </Link>
            </div>
          </div>
        )}
      </div>
    </LoginLayout>
  )
}
