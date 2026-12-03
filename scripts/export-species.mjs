// Exports the species dataset embedded in the frontend bundle to JSON so that
// tools outside the frontend (the WoRMS audit, the database seed) read one file.
// Run with: node scripts/export-species.mjs
import { writeFileSync } from 'node:fs'
import { SPECIES } from '../frontend/src/data/species.ts'

const out = new URL('../data/legacy/species.json', import.meta.url)
const sorted = [...SPECIES].sort((a, b) => a.dexNumber - b.dexNumber)
writeFileSync(out, JSON.stringify(sorted, null, 2) + '\n')
console.log(`wrote ${sorted.length} species`)
