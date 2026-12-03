import { useMemo, useState, type FC } from 'react'
import { Link } from 'react-router-dom'
import type { SpeciesSummary } from '@/api/client'
import { useSpecies } from '@/hooks/useNudibranchQuery'
import { SpeciesCard } from '@/components/SpeciesCard'
import { FilterBar } from '@/components/FilterBar'

const NONE: SpeciesSummary[] = []

export const DexGrid: FC = () => {
  const { data: species = NONE, isLoading, isError, refetch } = useSpecies()
  const [search, setSearch] = useState('')
  const [region, setRegion] = useState<string>('all')
  const [family, setFamily] = useState('all')

  const families = useMemo(
    () =>
      Array.from(
        new Set(species.map((s) => s.family).filter((f): f is string => Boolean(f)))
      ).sort(),
    [species]
  )

  const filtered = useMemo(() => {
    const query = search.trim().toLowerCase()
    return species.filter((s) => {
      const matchesQuery =
        !query ||
        s.commonName.toLowerCase().includes(query) ||
        s.scientificName.toLowerCase().includes(query)
      const matchesRegion = region === 'all' || s.regions.includes(region)
      const matchesFamily = family === 'all' || s.family === family
      return matchesQuery && matchesRegion && matchesFamily
    })
  }, [species, search, region, family])

  return (
    <div className="page dexgrid">
      <section className="dexgrid__hero">
        <p className="eyebrow">Field guide · {species.length} species</p>
        <h1 className="dexgrid__title">The NudiCodex</h1>
        <p className="dexgrid__lede">
          The ocean&apos;s most extravagant animals, catalogued. Browse the sea slugs, read each
          field entry, and log every species you&apos;ve seen across the world&apos;s dive regions.
        </p>
        <p className="dexgrid__tip">
          Tip: tap the <span className="dexgrid__tip-mark">+</span> on any card to log a sighting —
          no need to open the page. Track your progress and unlock achievements under{' '}
          <Link to="/progress" className="link">
            Regions
          </Link>
          .
        </p>
      </section>

      <FilterBar
        search={search}
        onSearch={setSearch}
        activeRegion={region}
        onRegion={setRegion}
        activeFamily={family}
        onFamily={setFamily}
        families={families}
        resultCount={filtered.length}
        totalCount={species.length}
      />

      {isLoading ? (
        <div className="species-grid">
          {Array.from({ length: 8 }).map((_, i) => (
            <div key={i} className="species-card species-card--skeleton" />
          ))}
        </div>
      ) : isError ? (
        <div className="empty" role="alert">
          <p className="empty__glyph" aria-hidden="true">
            🌊
          </p>
          <h2>The codex could not be loaded</h2>
          <p>The species service is not answering. Your logged sightings are safe.</p>
          <button type="button" className="btn" onClick={() => void refetch()}>
            Try again
          </button>
        </div>
      ) : filtered.length === 0 ? (
        <div className="empty">
          <p className="empty__glyph" aria-hidden="true">
            🌊
          </p>
          <h2>No species match</h2>
          <p>Try clearing the search or picking a different region.</p>
          <button
            type="button"
            className="btn"
            onClick={() => {
              setSearch('')
              setRegion('all')
              setFamily('all')
            }}
          >
            Reset filters
          </button>
        </div>
      ) : (
        <div className="species-grid">
          {filtered.map((s, i) => (
            <SpeciesCard key={s.slug} species={s} index={i} />
          ))}
        </div>
      )}
    </div>
  )
}
