/**
 * React Query hooks for the species catalogue.
 */

import { useQuery } from '@tanstack/react-query'
import { fetchAllSpecies, fetchSpecies } from '@/api/client'

const DAY = 24 * 60 * 60 * 1000

/** Every species, ordered by Dex number. */
export const useSpecies = () => {
  return useQuery({
    queryKey: ['species'],
    queryFn: fetchAllSpecies,
    staleTime: DAY,
  })
}

/** One species by slug; `data` is null when the slug is unknown. */
export const useSpeciesDetail = (slug: string) => {
  return useQuery({
    queryKey: ['species', slug],
    queryFn: () => fetchSpecies(slug),
    enabled: !!slug,
    staleTime: DAY,
  })
}
