import { expect, type Locator, type Page } from '@playwright/test'
import { seedIdp } from '../../../lib/qa/authSeed'
import type { Operator } from '../../../lib/qa/operator'

// Page helpers of the console Identity providers lane (docs/qa/README.md).

export {
  getIdp,
  HEADER_KBD,
  pickHeaderAction,
  pickRowAction,
  seedClient,
  seedIdp,
  SERVER_ERROR,
  SERVER_ERROR_TEXT,
  typeConfirmName,
  type IdpApi,
} from '../../../lib/qa/authSeed'

export const CREATE = { method: 'POST', path: '/api/v1/identity_providers' } as const
export const update = (id: string) => ({ method: 'PUT', path: `/api/v1/identity_providers/${id}` }) as const
export const setStatus = (id: string) => ({ method: 'PUT', path: `/api/v1/identity_providers/${id}/status` }) as const
export const remove = (id: string) => ({ method: 'DELETE', path: `/api/v1/identity_providers/${id}` }) as const
export const TEST = { method: 'POST', path: '/api/v1/identity_providers/test' } as const
export const connect = (clientId: string) => ({ method: 'POST', path: `/api/v1/clients/${clientId}/identity_providers` }) as const

/** A self-signed X.509 certificate (PEM) for a SAML provider; it signs nothing. */
export const SAML_CERT = `-----BEGIN CERTIFICATE-----
MIIDJTCCAg2gAwIBAgIUNiQdGqx5p2Czaw0YLM8EiJuYhm4wDQYJKoZIhvcNAQEL
BQAwIjEgMB4GA1UEAwwXcWEtc2FtbC1pZHAuZXhhbXBsZS5jb20wHhcNMjYxMjIz
MDQ1NjU4WhcNMzYxMjIwMDQ1NjU4WjAiMSAwHgYDVQQDDBdxYS1zYW1sLWlkcC5l
eGFtcGxlLmNvbTCCASIwDQYJKoZIhvcNAQEBBQADggEPADCCAQoCggEBAIxWmJag
k1i0UwP8JVP/FcM2xLTFj8k+QWvLCCWFYXsGoGpaxTL0gRii9XROp2wyDZdd3AOQ
4k6CkGqPdp20lVgW3+EMy9ExKPVCoSoFk1izi2STT86eDOQ5o92fIp6p5Ksss25P
xxMJPEb91/KXMLbYKrp0wTOBvjEqn0xW/9X7g8gvrKG5LaZ61mfZao1shL6wYuPW
EJnbGS7qyCkLK4hB7lupw0qTmr82eacYlCxEvB0WBA39KbDRMGQGGDFbnSjQXyng
FrXOLBFG9ejMkK2duPMyb1g29wSUXIfQbFSGfuWLve+MAC2s51wjxfCHMobBbax3
JSScNoJzaX5zefMCAwEAAaNTMFEwHQYDVR0OBBYEFKOhdL1eB90ihEV5UIYkFG0X
fGcJMB8GA1UdIwQYMBaAFKOhdL1eB90ihEV5UIYkFG0XfGcJMA8GA1UdEwEB/wQF
MAMBAf8wDQYJKoZIhvcNAQELBQADggEBADq0URE4EieVLqfyWGo01r2J1mW3OZlO
u5EdBNmPvirt3krDFPOuwaYzdUJnJYEydj4G43k4aO0MQQAwVnSTLd80aag3AKg0
LmJsSV3Ob93NxBXiToOP75gqWeet2FKjOKZDDjOrnZlvTmcNiXYTKKeXyZBhlaRF
WKYzGksJgrPdCgLfCXNb+VoNXrwefUkjRFGZbgEr5lsiWHJajvtJWEHgRLwoboFw
9a0ZVNTk7N6Tg2LW+j6nMHgYpifolK5DbiE2H8GvKveKDpUXbyDseJuUhD/I2AvY
KKpuiV8mNxnKLoc6e4OyLCiZClcNLJjQaBSYOoqT1pZLiFdfPJCZDgU=
-----END CERTIFICATE-----`

export type ProviderLabel = 'Google' | 'GitHub' | 'GitLab' | 'Facebook' | 'LinkedIn' | 'X (Twitter)' | 'AWS Cognito' | 'Auth0' | 'Microsoft Entra ID' | 'Maintainerd' | 'SAML 2.0'

/** The edit form at /providers/identity/:id/edit: every setting of a provider at once. */
export class IdpForm {
  constructor(private readonly page: Page) {}

  get name() { return this.page.getByRole('textbox', { name: /^Name \*$/ }) }
  get displayName() { return this.page.getByRole('textbox', { name: /^Display Name \*$/ }) }
  get provider() { return this.page.getByRole('combobox', { name: /^Provider/ }) }
  get status() { return this.page.getByRole('combobox', { name: /^Status/ }) }
  get allowRegistration() { return this.page.getByRole('switch', { name: 'Allow registration' }) }
  get tokenFederation() { return this.page.getByRole('switch', { name: 'Allow token federation' }) }
  get tokenExchange() { return this.page.getByRole('switch', { name: 'Allow token exchange' }) }
  get audiences() { return this.page.getByRole('textbox', { name: 'Allowed audiences' }) }
  get issuer() { return this.page.getByRole('textbox', { name: /^Issuer URL/ }) }
  get clientId() { return this.page.getByRole('textbox', { name: /Client ID/ }) }
  get secret() { return this.page.getByRole('textbox', { name: /Client Secret/ }) }
  get jit() { return this.page.getByRole('switch', { name: 'Just-in-Time Provisioning' }) }
  get emailDomains() { return this.page.getByRole('textbox', { name: 'Email Domains' }) }
  get scopes() { return this.page.getByRole('textbox', { name: 'Scopes' }) }
  get test() { return this.page.getByRole('button', { name: 'Test Connection' }) }
  get update() { return this.page.getByRole('button', { name: 'Update Provider' }) }
  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get summary() { return this.page.getByRole('alert').filter({ hasText: /need attention|needs attention/ }) }

  textbox(label: string | RegExp) {
    return this.page.getByRole('textbox', { name: label })
  }

  /** The inline error under the control labelled `label`. */
  errorOf(control: Locator) {
    return this.page.getByRole('group').filter({ has: control }).getByRole('alert')
  }

  /** The form of a new Auth0 provider of its own; returns its id. */
  async openNew(operator: Operator): Promise<string> {
    const { id } = await seedIdp(operator)
    await this.openEdit(id)
    return id
  }

  async openEdit(id: string): Promise<void> {
    await this.page.goto(`/providers/identity/${id}/edit`)
    await expect(this.update).toBeEnabled()
    await expect(this.name).not.toHaveValue('')
  }

  async chooseProvider(label: ProviderLabel): Promise<void> {
    await this.provider.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.provider).toHaveText(label)
  }

  async chooseStatus(label: 'Active' | 'Inactive'): Promise<void> {
    await this.status.click()
    await this.page.getByRole('option', { name: label, exact: true }).click()
    await expect(this.status).toHaveText(label)
  }

  /** Fills an active Auth0 provider completely. */
  async fillAuth0(name: string, suffix: string): Promise<void> {
    await this.name.fill(name)
    await this.displayName.fill(`QA IdP ${name}`)
    await this.chooseProvider('Auth0')
    await this.issuer.fill(`https://qa-${suffix}.auth0.com`)
    await this.clientId.fill(`qa-client-${suffix}`)
    await this.secret.fill('qa-client-secret')
  }
}

/** The steps of a new identity provider at /providers/identity/create (UIX-389). */
export class NewIdp {
  constructor(private readonly page: Page) {}

  get cancel() { return this.page.getByRole('button', { name: 'Cancel' }) }
  get next() { return this.page.getByRole('button', { name: 'Next', exact: true }) }
  get back() { return this.page.getByRole('button', { name: 'Back', exact: true }) }
  get turnOn() { return this.page.getByRole('button', { name: /^(Turn on|Saving…)$/ }) }
  get clientId() { return this.page.getByRole('textbox', { name: /Client ID/ }) }
  get secret() { return this.page.getByRole('textbox', { name: /Client Secret/ }) }
  get issuer() { return this.page.getByRole('textbox', { name: /^Issuer URL/ }) }
  title(name: string | RegExp) { return this.page.getByRole('heading', { name, level: 2 }) }
  provider(label: ProviderLabel | 'Another Maintainerd') { return this.page.getByRole('radio', { name: new RegExp(`^${label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`) }) }
  app(name: string) { return this.page.getByRole('group', { name: 'Applications' }).getByRole('checkbox', { name: new RegExp(name) }) }
  errorOf(control: Locator) { return this.page.getByRole('group').filter({ has: control }).getByRole('alert') }

  async open(): Promise<void> {
    await this.page.goto('/providers/identity/create')
    await expect(this.title('Who should check your users?')).toBeVisible()
  }

  /** From the start to the Connect step. The provider is saved from here on, switched off. */
  async openConnect(label: ProviderLabel): Promise<void> {
    await this.open()
    await this.provider(label).check({ force: true })
    await this.next.click()
    await expect(this.title(`Connect ${label}`)).toBeVisible()
  }

  /** On to the third step with the keys of a provider that has an id and a secret. */
  async connect(keys: { issuer?: string; clientId?: string; secret?: string } = {}): Promise<void> {
    if (keys.issuer) await this.issuer.fill(keys.issuer)
    await this.clientId.fill(keys.clientId ?? 'qa-client')
    await this.secret.fill(keys.secret ?? 'qa-secret')
    await this.next.click()
    await expect(this.title('Who can use it?')).toBeVisible()
  }
}

/** The Identity Providers tab narrowed to one provider by search. */
export async function openListingFor(page: Page, name: string) {
  await page.goto(`/providers/identity?search=${encodeURIComponent(name)}`)
  const row = page.getByRole('row').filter({ hasText: name })
  await expect(row).toHaveCount(1)
  return row
}

export async function openDetails(page: Page, idp: { id: string; displayName: string }, tab?: 'Connection' | 'Configuration' | 'Connected Clients'): Promise<void> {
  await page.goto(`/providers/identity/${idp.id}`)
  await expect(page.getByRole('heading', { name: idp.displayName })).toBeVisible()
  if (tab) await page.getByRole('tab', { name: tab }).click()
}

export function dialogOf(page: Page, name: string | RegExp): Locator {
  return page.getByRole('dialog', { name })
}
