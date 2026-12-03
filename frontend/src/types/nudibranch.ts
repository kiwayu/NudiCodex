/**
 * Types the frontend owns. Species types are generated from the API's OpenAPI
 * document; see src/api/client.ts.
 */

/** A region id as the API returns it, such as "coral-triangle". */
export type RegionId = string

export interface Region {
  id: RegionId
  name: string
  ocean: string
  blurb: string
  /** Accent colour (hex) used for this region across the UI */
  accent: string
}
