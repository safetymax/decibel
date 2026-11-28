# Decibel Effect Format (DEF) v1

A profile effect is a JSON document that the client draws itself. It cannot contain code, CSS or HTML, and every
value is a bounded integer, an enum or a `#hex` color. Validated identically by the server
(`server/internal/profile`) and the client (`client/src/lib/def/validate.ts`); shared vectors in `shared/vectors/def.json`.

```json
{ "v": 1, "duration_ms": 6000, "loop": true, "trigger": "always",
  "layers": [ { "kind": "gradient", "stops": [ {"color": "#0b1026ff", "at": 0}, {"color": "#2b3a7aff", "at": 1000} ], "angle": 165 } ] }
```

- `duration_ms` 400..20000, `trigger` `always` | `hover` | `open`, 1..8 layers, at most 3 layers with `keys`.
- Positions and fractions are in thousandths (0..1000) of the card.

| kind | fields |
|---|---|
| gradient | `stops` (2..6 of `{color "#rrggbbaa", at}`), `angle` 0..359 |
| image | `asset` (hash uploaded by you), `x y w h` 0..1000, `opacity` 0..1000 |
| particles | `shape` dot/spark/star/asset hash, `color`, `rate` 1..40/s, `max` 1..60, `life_ms` 200..5000, `speed` 0..1000, `gravity` -1000..1000, `area` card/avatar/name |
| frame | `target` avatar/card, `color`, `width` 1..12, `style` solid/double/glow |
| name | `colors` (1..4 `#rrggbb`), `glow` 0..1000 |

Any layer may add `easing` (`linear`|`ease`) and `keys`: up to 12 `{at, opacity?, x?, y?, scale? (0..4000), rotate? (tenths of a degree), hue? (0..360)}` in time order.

**Flash check:** each animated layer's brightness is simulated at 60 Hz over two loops. More than two brightness swings of
10% or more inside any one second (more than one flash per second) rejects the effect with `def_flash`. This is stricter
than WCAG 2.3.1 on purpose. Viewers can also turn off other people's effects or reduce motion.
