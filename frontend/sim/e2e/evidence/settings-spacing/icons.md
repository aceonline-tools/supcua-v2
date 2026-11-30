# Settings card title icons

All icons already exist in `src/lib/icons.ts`; no paths or dependencies added.

| Card (English / Vietnamese) | Icon | Meaning |
|---|---|---|
| Appearance / Giao diện | `sun` | Display appearance and theme |
| Game focus / Focus game | `locate-fixed` | Detecting and targeting the focused game |
| Overlay / Overlay | `monitor` | On-screen status display |
| Configuration / Cấu hình | `settings` | Application configuration |
| License / Giấy phép | `key` | License and access |

Each title uses a decorative `Icon` (`aria-hidden=true`), 14×14px, with a 6px text gap. The Settings-scoped flex rule centres icons in the existing 20px title line; header and row padding remain unchanged. Actual title labels and centre measurements are recorded in `after/measurements.json`.
