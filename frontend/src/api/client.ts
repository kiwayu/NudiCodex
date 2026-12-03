/**
 * Client for the NudiCodex API. The types come from api/openapi.yaml through
 * `npm run gen:api`; nothing here restates the shape of a response.
 */

import type { components } from './schema'

export type SpeciesSummary = components['schemas']['SpeciesSummary']
export type SpeciesDetail = components['schemas']['SpeciesDetail']
type SpeciesPage = components['schemas']['SpeciesPage']

export class ApiError extends Error {
  readonly status: number

  constructor(status: number, path: string) {
    super(`GET ${path} answered ${status}`)
    this.status = status
  }
}

const get = async <T>(path: string): Promise<T> => {
  const response = await fetch(path, { headers: { Accept: 'application/json' } })
  if (!response.ok) throw new ApiError(response.status, path)
  return (await response.json()) as T
}

/** Every species in dex order, following the API's pages to the end. */
export const fetchAllSpecies = async (): Promise<SpeciesSummary[]> => {
  const all: SpeciesSummary[] = []
  let after: number | undefined = 0
  while (after !== undefined) {
    const page: SpeciesPage = await get<SpeciesPage>(`/v1/species?limit=200&after=${after}`)
    all.push(...page.items)
    after = page.next
  }
  return all
}

/** One species, or null when no species has the slug. */
export const fetchSpecies = async (slug: string): Promise<SpeciesDetail | null> => {
  try {
    return await get<SpeciesDetail>(`/v1/species/${encodeURIComponent(slug)}`)
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) return null
    throw error
  }
}
