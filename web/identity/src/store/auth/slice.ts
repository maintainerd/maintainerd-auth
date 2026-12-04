/**
 * Auth Slice
 * Redux slice for authentication state management
 */

import { createSlice } from '@reduxjs/toolkit'
import { authExtraReducers } from './extra-reducers'
import type { AuthState } from './types'

const initialState: AuthState = {
  status: 'unknown',
  account: null,
  profile: null,
  roles: [],
  permissions: [],
  isAuthenticated: false,
  isLoading: false,
  error: null
}

const authSlice = createSlice({
  name: 'auth',
  initialState,
  reducers: {},
  extraReducers: authExtraReducers
})

export default authSlice.reducer
