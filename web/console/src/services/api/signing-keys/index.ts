/**
 * Signing keys (TOK-003/004/021, PLT-017): the deployment-wide token signing
 * key set. Root tenant only, `security:rotate-keys`, step-up on every write.
 */

import { get, post } from '../client'
import { unwrap } from '../_lib/unwrap'
import type { ApiResponse } from '../types'

export interface SigningKey {
  kid: string
  algorithm: string
  use: string
  status: string
  /** The key new tokens are signed with; the others only verify. */
  signing: boolean
  public_key_pem: string
  rotated_at?: string
  expires_at?: string
  created_at: string
}

const BASE = '/oauth/signing-keys'

export async function fetchSigningKeys(): Promise<SigningKey[]> {
  return unwrap(await get<ApiResponse<SigningKey[]>>(BASE), 'components.services.failed.listSigningKeys')
}

export async function rotateSigningKey(): Promise<void> {
  await post(`${BASE}/rotate`)
}

export async function retireSigningKey(kid: string): Promise<void> {
  await post(`${BASE}/${encodeURIComponent(kid)}/retire`)
}

export async function markSigningKeyCompromised(kid: string): Promise<void> {
  await post(`${BASE}/${encodeURIComponent(kid)}/compromise`)
}
