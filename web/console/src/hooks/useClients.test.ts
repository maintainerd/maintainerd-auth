import { describe, expect, it } from 'vitest'
import { clientListQuery } from './useClients'

describe('clientListQuery (UIX-021)', () => {
  it('maps the listing labels to the API filters', () => {
    expect(clientListQuery({ registration: 'self-registered', is_system: 'regular', page: 1 })).toEqual({
      registered_via: 'dcr',
      is_system: false,
      page: 1,
    })
    expect(clientListQuery({ registration: 'operator' })).toEqual({ registered_via: 'console' })
    expect(clientListQuery({})).toEqual({})
  })
})
