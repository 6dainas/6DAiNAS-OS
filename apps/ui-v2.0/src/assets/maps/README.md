# Security map geometry

`natural-earth-50m.svg` is generated from Natural Earth 1:50m physical land
v5.1.2. Natural Earth data is public domain and may be used and modified in
commercial projects.

- Source: <https://github.com/nvkelso/natural-earth-vector/blob/v5.1.2/geojson/ne_50m_land.geojson>
- Source SHA-256: `e874b27a51d146452be360cafb3cc50c86001074a67d534113e6534682f9826b`
- Generator: `scripts/generate-natural-earth-map.mjs`
- Projection: equirectangular, `x = longitude + 180`, `y = 90 - latitude`
- SVG viewport: `360 × 180` (true 2:1 geographic aspect ratio)

Regenerate explicitly with `pnpm map:generate`. The normal application build
uses the committed SVG and never downloads map data at runtime.
