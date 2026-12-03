// Exports the datasets embedded in the frontend bundle to JSON so that tools
// outside the frontend (the WoRMS audit, the database seed) read plain files.
// Run with: node scripts/export-species.mjs
import { writeFileSync } from 'node:fs'
import { SPECIES } from '../frontend/src/data/species.ts'
import { REGIONS } from '../frontend/src/data/regions.ts'

const write = (name, rows) => {
  writeFileSync(new URL(`../data/legacy/${name}.json`, import.meta.url), JSON.stringify(rows, null, 2) + '\n')
  console.log(`wrote ${rows.length} ${name}`)
}

write('species', [...SPECIES].sort((a, b) => a.dexNumber - b.dexNumber))
write('regions', REGIONS)
