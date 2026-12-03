import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useCollectionStore } from './collectionStore'

// The store persists to localStorage, which the Node test environment lacks.
const saved = vi.hoisted(() => {
  const saved = new Map<string, string>()
  globalThis.localStorage = {
    getItem: (key: string) => saved.get(key) ?? null,
    setItem: (key: string, value: string) => void saved.set(key, value),
    removeItem: (key: string) => void saved.delete(key),
  } as Storage
  return saved
})

const store = () => useCollectionStore.getState()

describe('collection', () => {
  beforeEach(() => store().reset())

  it('logs a species once and keeps the first date when a region is added', () => {
    store().markSeen('chromodoris-annae', 'red-sea')
    const first = store().sightings['chromodoris-annae']?.firstSeenAt

    store().markSeen('chromodoris-annae', 'red-sea')
    store().addRegion('chromodoris-annae', 'atlantic')

    const sighting = store().sightings['chromodoris-annae']
    expect(sighting?.regions).toEqual(['red-sea', 'atlantic'])
    expect(sighting?.firstSeenAt).toBe(first)
  })

  it('toggles a sighting on and off', () => {
    store().toggleSeen('jorunna-parva')
    expect(store().sightings['jorunna-parva']).toBeDefined()
    store().toggleSeen('jorunna-parva')
    expect(store().sightings['jorunna-parva']).toBeUndefined()
  })

  it('toggles favourites and bucket list independently of sightings', () => {
    store().toggleFavourite('jorunna-parva')
    store().toggleBucket('elysia-crispata')
    expect(Object.keys(store().favourites)).toEqual(['jorunna-parva'])
    expect(Object.keys(store().bucketList)).toEqual(['elysia-crispata'])
    expect(store().sightings).toEqual({})

    store().toggleFavourite('jorunna-parva')
    expect(store().favourites).toEqual({})
  })

  it('saves the collection to localStorage', () => {
    store().markSeen('jorunna-parva', 'red-sea')
    expect(saved.get('nudicodex-collection')).toContain('jorunna-parva')
  })

  it('reset clears everything', () => {
    store().markSeen('jorunna-parva')
    store().toggleFavourite('jorunna-parva')
    store().toggleBucket('jorunna-parva')
    store().reset()
    expect(store().sightings).toEqual({})
    expect(store().favourites).toEqual({})
    expect(store().bucketList).toEqual({})
  })
})
