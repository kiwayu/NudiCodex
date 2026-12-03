// Exports the region list the frontend bundles to JSON, so the database seed
// reads a plain file. Run with: node scripts/export-regions.mjs
//
// The species list is not exported: data/legacy/species.json is its source.
import { writeFileSync } from 'node:fs'
import { REGIONS } from '../frontend/src/data/regions.ts'

writeFileSync(new URL('../data/legacy/regions.json', import.meta.url), JSON.stringify(REGIONS, null, 2) + '\n')
console.log(`wrote ${REGIONS.length} regions`)
