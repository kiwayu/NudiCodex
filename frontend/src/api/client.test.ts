import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, fetchAllSpecies, fetchSpecies } from './client'

const answer = (status: number, body: unknown = {}) =>
  Promise.resolve(new Response(JSON.stringify(body), { status }))

afterEach(() => vi.unstubAllGlobals())

describe('fetchAllSpecies', () => {
  it('follows next until the last page and keeps the order', async () => {
    const fetchMock = vi
      .fn()
      .mockImplementationOnce(() => answer(200, { items: [{ slug: 'a' }, { slug: 'b' }], next: 2 }))
      .mockImplementationOnce(() => answer(200, { items: [{ slug: 'c' }] }))
    vi.stubGlobal('fetch', fetchMock)

    const species = await fetchAllSpecies()

    expect(species.map((s) => s.slug)).toEqual(['a', 'b', 'c'])
    expect(fetchMock.mock.calls.map((call): unknown => call[0])).toEqual([
      '/v1/species?limit=200&after=0',
      '/v1/species?limit=200&after=2',
    ])
  })

  it('fails when a page fails, rather than returning part of the catalogue', async () => {
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockImplementationOnce(() => answer(200, { items: [{ slug: 'a' }], next: 1 }))
        .mockImplementationOnce(() => answer(500))
    )
    await expect(fetchAllSpecies()).rejects.toBeInstanceOf(ApiError)
  })
})

describe('fetchSpecies', () => {
  it('returns null for an unknown slug', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => answer(404))
    )
    expect(await fetchSpecies('no-such-slug')).toBeNull()
  })

  it('throws on any other failure, so an outage is not shown as "not found"', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => answer(503))
    )
    await expect(fetchSpecies('chromodoris-annae')).rejects.toMatchObject({ status: 503 })
  })
})
