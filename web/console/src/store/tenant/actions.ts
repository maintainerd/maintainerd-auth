import { createAsyncThunk } from '@reduxjs/toolkit'
import { fetchTenantBootstrap } from '@/services/api/tenants'

// Resolve the tenant for the current host via the backend bootstrap endpoint.
// The backend resolves the tenant from the FULL host — the console passes the
// whole host and never parses a slug itself.
export const bootstrapTenantAsync = createAsyncThunk(
  'tenant/bootstrap',
  async (domain: string) => {
    return await fetchTenantBootstrap(domain)
  }
)
