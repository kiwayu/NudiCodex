import type { FC } from 'react'
import type { SpeciesDetail } from '@/api/client'
import { formatSize, formatDepth, formatTemp } from '@/utils/formatters'

interface SpecimenReadoutProps {
  species: SpeciesDetail
}

/**
 * The signature element: a monospace "specimen label" of dive metrics, styled
 * like a dive-computer readout.
 */
export const SpecimenReadout: FC<SpecimenReadoutProps> = ({ species }) => {
  const rows: Array<{ label: string; value: string }> = [
    { label: 'Length', value: formatSize(species.sizeMm.min, species.sizeMm.max) },
    { label: 'Depth', value: formatDepth(species.depthM.min, species.depthM.max) },
    { label: 'Water', value: formatTemp(species.waterTempC.min, species.waterTempC.max) },
    { label: 'Group', value: species.group },
  ]

  return (
    <dl className="readout" aria-label="Specimen data">
      {rows.map((row) => (
        <div key={row.label} className="readout__row">
          <dt>{row.label}</dt>
          <dd>{row.value}</dd>
        </div>
      ))}
    </dl>
  )
}
