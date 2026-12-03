/**
 * Collection state: species the diver has seen (and where), plus their favourites
 * and bucket-list. Kept in localStorage.
 */

import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { RegionId } from '@/types/nudibranch'

export interface Sighting {
  speciesId: string
  regions: RegionId[]
  firstSeenAt: string
}

/** speciesId -> ISO timestamp the entry was added. */
type Stamped = Record<string, string>

interface CollectionState {
  sightings: Record<string, Sighting>
  favourites: Stamped
  bucketList: Stamped

  markSeen: (speciesId: string, region?: RegionId) => void
  toggleSeen: (speciesId: string) => void
  addRegion: (speciesId: string, region: RegionId) => void
  removeSeen: (speciesId: string) => void
  toggleFavourite: (speciesId: string) => void
  toggleBucket: (speciesId: string) => void
  reset: () => void
}

const now = (): string => new Date().toISOString()

export const useCollectionStore = create<CollectionState>()(
  persist(
    (set) => ({
      sightings: {},
      favourites: {},
      bucketList: {},

      markSeen: (speciesId, region) =>
        set((state) => {
          const existing = state.sightings[speciesId]
          const regions = existing ? [...existing.regions] : []
          if (region && !regions.includes(region)) regions.push(region)
          const sighting: Sighting = {
            speciesId,
            regions,
            firstSeenAt: existing?.firstSeenAt ?? now(),
          }
          return { sightings: { ...state.sightings, [speciesId]: sighting } }
        }),

      toggleSeen: (speciesId) =>
        set((state) => {
          if (state.sightings[speciesId]) {
            const next = { ...state.sightings }
            delete next[speciesId]
            return { sightings: next }
          }
          const sighting: Sighting = { speciesId, regions: [], firstSeenAt: now() }
          return { sightings: { ...state.sightings, [speciesId]: sighting } }
        }),

      addRegion: (speciesId, region) =>
        set((state) => {
          const existing = state.sightings[speciesId]
          const regions = existing ? [...existing.regions] : []
          if (!regions.includes(region)) regions.push(region)
          const sighting: Sighting = {
            speciesId,
            regions,
            firstSeenAt: existing?.firstSeenAt ?? now(),
          }
          return { sightings: { ...state.sightings, [speciesId]: sighting } }
        }),

      removeSeen: (speciesId) =>
        set((state) => {
          const next = { ...state.sightings }
          delete next[speciesId]
          return { sightings: next }
        }),

      toggleFavourite: (speciesId) =>
        set((state) => {
          const next = { ...state.favourites }
          if (next[speciesId]) {
            delete next[speciesId]
          } else {
            next[speciesId] = now()
          }
          return { favourites: next }
        }),

      toggleBucket: (speciesId) =>
        set((state) => {
          const next = { ...state.bucketList }
          if (next[speciesId]) {
            delete next[speciesId]
          } else {
            next[speciesId] = now()
          }
          return { bucketList: next }
        }),

      reset: () => set({ sightings: {}, favourites: {}, bucketList: {} }),
    }),
    { name: 'nudicodex-collection' }
  )
)
