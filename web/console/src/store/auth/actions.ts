import { createAsyncThunk } from '@reduxjs/toolkit'
import {
  fetchAccount,
  validateAuthentication as validateAuth,
} from '@/services'

export const initializeAuthAsync = createAsyncThunk(
  'auth/initialize',
  async () => {
    const account = await validateAuth()
    return account
  }
)

// refreshAccountAsync re-reads /account using the current (cookie) session and
// syncs the full auth state. Used after events that change the account but
// happen outside login (e.g. profile creation) so routing reflects the live
// email_verified + profiles state.
export const refreshAccountAsync = createAsyncThunk(
  'auth/refreshAccount',
  async () => {
    return await fetchAccount()
  }
)
