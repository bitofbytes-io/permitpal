# Build plan: PermitPal "On the Road"

Replace the 60-house town with a dusk view through a windshield. The driver's 60 hours are a real drive across North Carolina on US 64, from Murphy to Manteo. Every drive logged moves them down the road, lights street lamps for night hours, and changes the scenery.

Written December 26, 2026 against `main` at `242c254`. No app code has been changed. Everything in `design/on-the-road/` is new and uncommitted, and the paths below are relative to it.

**Start here:** open `mockups/reference-laptop.jpg`, `mockups/reference-phone.jpg` and `mockups/reference-icon.jpg`. Then open `mockups/Road.dc.html` in a browser and press + and Add to see it work. The same boards are on the [design canvas](https://claude.ai/artifact/VfLHdH8aib98kvGutGGYj9#artboard-Road), which only the owner can open. `AGENTS.md` at the repo root applies to all of this work.

## 1. Rules for this build

- **Merging deploys.** A push to `main` goes to production automatically. Work on branches, open pull requests, and let Daniel merge.
- **Daniel approves the look before the switch.** PR 3 needs screenshots of every section at 1440×940, 1366×650, 768×1024 and 390×844.
- **No migration.** Everything shown comes from data the app already stores.
- **The audience is older teenagers.** Keep achievement, avoid cute: no mascots, confetti, or cheering copy.
- **Hours lead, skills follow.** Skills appear on Today only as a nav link.

### Decided

| Topic | Decision |
|---|---|
| Which hours move the car | **Credited** hours (`HourCredit`), as the houses do now. Milestone badges and the banner keep using **recorded** hours, unchanged. |
| Theme | Always dusk. The sky toggle and the light theme go away. |
| Other screens | Hours, Skills, Road test, sign-in and the save-error page have no mockups. Design them from section 9 and include them in the PR 3 screenshots. |
| Image storage | All scenes are committed: roughly 18 MB for four, 36 MB for eight. That is server storage. A visitor downloads one or two pictures, never the set (section 7). |
| Page structure | Still one page with `#today`, `#hours`, `#skills` and `#road-test`, so existing links such as `#requirement-parking` keep working. |
| Three.js | Removed. Scenes are pre-rendered images, so it works without WebGL. |
| Roadside posts | Part of the picture. The mockup counted them down, but the far ones are too small to count. |
| Lamps | One complete picture per lamp count, 0 to 10. Cropped lamp patches were tested and rejected, because render noise makes the crop edges unreliable. |

**Daniel confirmed on December 26:** always dusk is fine, and the builder designs Hours, Skills, Road test and sign-in itself, using the brief in section 9.

## 2. What is in this folder

| Path | Use |
|---|---|
| `mockups/*.dc.html` | Working mockups. All measurements are inline styles in design pixels. `support.js` is only a local viewer. |
| `mockups/reference-*.jpg` | What the result should look like. `reference-scenes.jpg` shows all four scenes at laptop and phone framing (quick test renders). |
| `icons/` | Finished favicon and app icon set, plus the script that generates it. |
| `render/route64.json` | The true US 64 path as 320 `[x, y, t]` points, the hour knots `KN`, and 29 towns as `[name, hours, x, y]`. |
| `render/scene.py` | The 3D scene (Blender as a Python package). |
| `render/plates.py`, `contrast.py` | Color grading and WebP export; text contrast check. |
| `mockups/img/relief.webp` | The terrain map, ready to use. |

Do not ship `mockups/img/desk*.jpg`, `phone*.jpg` or `v_*.jpg`. They are mockup framings, without the extra width or the full set of lamp counts.

## 3. What must keep working

These are easy to lose in a redesign. Each one is either tested today or relied on by drivers.

- The save queue in `static/dashboard.js`: one save at a time, drafts kept, edited saves cancelled, text-only errors.
- `POST /save/drive`, `/save/profile`, `/save/requirements/{key}`, and the older `/profile` and `/requirements/{key}`.
- Hidden fields `form_driver`, `base_total`, `base_night`, `base_entries`, and the 400 and retry behavior around them.
- Quick entry: ±30 minute steps, the exact-minutes dialog `#drive-time`, `data-used`, `data-cap`, `data-limit`, and "Save your edits to totals and dates first."
- Forms that work with JavaScript off, through real `action` URLs and redirects.
- Milestone banner, last-drive nudge, ready estimate, appointment warnings, weekly credit chart and its tables.
- Account menu with "Welcome back, …!", "Edit totals and dates" and Logout.
- `role="status"`, `role="alert"` and `aria-live` feedback; focus outlines; `prefers-reduced-motion`.
- The CSP. No inline event handlers and no `data:` images (`img-src 'self'`). Inline `style` attributes are allowed.

## 4. Page structure

Two layers. The **scene** stays on the page so it can cross-fade. The **panel** is replaced by htmx on every hours save, as now.

```
html.road
  body
    #road-state      hidden, data-road='{…}', swapped out of band
    #road            persistent: .scene (images) and #road-head, the headline and sign (swapped out of band)
    header.top       brand, nav, account menu (moved out of the panel)
    main
      #progress-panel      swapped with outerHTML, as now
        #today             #drive-form, #drive-time, map, hours column, milestone banner
        #hours             unchanged content, plus #ready-estimate at the top
      #skills              #practice-focus moves to the top of this section
      #road-test
```

**The server renders the finished state.** Headline, sign, map paths, odometer, bars and image URLs are all in the HTML, so the page is right with JavaScript off. JavaScript only previews a draft and animates from the old state to the new one.

Swap changes:

- `ProfileUpdate` sends `#road-state`, `#road-head`, `ProgressPanel`, `RoadTestReadinessCard` and `WhatsLeft`.
- `RequirementUpdate` drops the town state, the headline and `practiceSummary`. It keeps `PracticeFocus`, `RoadTestReadinessCard` and `ReadyEstimateSign`.
- `#ready-estimate` stays inside `#progress-panel`, so `ProfileUpdate` needs no extra swap for it.

Three things in `static/dashboard.js` depend on the old layout:

- `updateLocation()` treats `#panel` as the scroller at 900 px and wider. The page itself now scrolls at every width.
- It measures `.top`. On phones the nav is a bottom bar, so use a fixed offset there.
- It dispatches `permitpal:replay` and listens for `permitpal:selection`, which only the town used. Remove both, but keep `followHash` on `hashchange`.

`document.querySelectorAll(".top nav a")` must still find the four links. Keep one `<nav>` and move it with CSS.

## 5. Route model

New file `internal/model/route.go`, with the data from `route64.json` embedded (`go:embed` a copy beside it). Work in whole minutes. This is the only place that knows the route: JavaScript must not repeat the math.

```go
// RouteFraction maps credited minutes to 0..1 along US 64, piecewise through
// the knots (0,0) (600,.17648) (1800,.50067) (2700,.76966) (3600,1).
func RouteFraction(minutes int) float64

type RouteStop struct{ Name string; Minutes int }

// NextStops returns up to three stops still ahead: the next two and Manteo.
func NextStops(minutes int) []RouteStop

// RouteAway rounds to 5 minutes and never shows less than 5.
func RouteAway(stop RouteStop, minutes int) int

// RoutePath returns SVG path data between two times, and RoutePoint a position.
func RoutePath(from, to int) string
func RoutePoint(minutes int) (x, y float64)
```

`t` in the data is distance along the real road. It is **not** the fraction of the drawn line's length, because the drawn line is simplified (at 38 h 30 m they are .65310 and .64901). For the animation, send the browser `marks`: the drawn-length fraction at every 30 minutes, 121 numbers, computed in Go. The script interpolates between marks and calls `getPointAtLength`.

### Stops for the headline and sign (minutes)

Hayesville 80, Franklin 270, Highlands 379, Brevard 600, Hendersonville 728, Rutherfordton 964, Morganton 1168, Lenoir 1268, Statesville 1530, Lexington 1800, Asheboro 1937, Siler City 2105, Raleigh 2384, Rocky Mount 2700, Williamston 3009, Plymouth 3139, Columbia 3342, Manteo 3600.

A stop counts as passed when `minutes >= stop`. The other towns in the data are left out because they sit too close together.

### Expected values (use these as the test table)

| Minutes | Fraction | Position | Sign |
|---|---|---|---|
| 0 | 0 | 135.3, 420.4 | Hayesville 1 h 20 m; Franklin 4 h 30 m; Manteo 60 h |
| 45 | .01324 | 152.9, 425.8 | Hayesville 35 m; Franklin 3 h 45 m; Manteo 59 h 15 m |
| 600 | .17648 | 323.9, 393.4 | Hendersonville 2 h 10 m; Rutherfordton 6 h 5 m; Manteo 50 h |
| 1800 | .50067 | 684.1, 286.1 | Asheboro 2 h 15 m; Siler City 5 h 5 m; Manteo 30 h |
| 2310 | .65310 | 887.9, 301.4 | Raleigh 1 h 15 m; Rocky Mount 6 h 30 m; Manteo 21 h 30 m |
| 2384 | .67521 | 918.7, 300.8 | Rocky Mount 5 h 15 m; Williamston 10 h 25 m; Manteo 20 h 15 m |
| 2460 | .69793 | 947.6, 295.7 | Rocky Mount 4 h; Williamston 9 h 10 m; Manteo 19 h |
| 3342 | .93397 | 1265.5, 271.6 | Manteo 4 h 20 m |
| 3599 | .99974 | 1349.3, 273.1 | Manteo 5 m |
| 3600+ | 1 | 1349.4, 273.5 | none ahead |

### View data

New `internal/ui/road.go`, replacing `townData`. JSON for `data-road`:

```json
{"minutes":2310,"night":390,"weekLeft":330,"scene":"city","lamps":6,"partial":0.5,"celebrate":false,"marks":[0,…,1]}
```

- `minutes` is credited and capped at 3600. `night` is capped at 600.
- `lamps` is `night / 60`. `partial` is the remainder divided by 60.
- Night stretches on the map come from `HourCredit.Timeline`: walk the spans in order, stop at 3600, and draw each `Night` span over the pink line.
- **`Timeline` can be empty while hours are not.** `CreditHours` returns totals without a timeline for profiles that have no journal. Draw the route to `minutes` in pink in that case.

## 6. Today screen

### Sizes

Define one CSS length for a design pixel, and place everything in the laptop scene with it, so the live sign text stays locked to the sign in the picture:

```css
--u: max(.88px, min(100vw / 1440, 100svh / 940));
left: calc(1000 * var(--u));
```

| Layout | When | How it works |
|---|---|---|
| **Cockpit** | width ≥ 1270 and height ≥ 800 | The mockup. A 1440×940 stage, centered. The image is 1920×940 with 240 extra pixels on each side, so 16:9 screens fill. Past that, fade the sides to `#070b14`. |
| **Compact** | every other width ≥ 600, including 1366×650 laptops, tablets and 200% zoom | Solid nav bar on top. Below it, a scene window showing design rows 80 to 400 of the laptop image, right-aligned, with `--u: max(.66px, 100vw / 1440)`. Below that, the dash as ordinary HTML on a glass-styled panel at normal text sizes. Three columns from 900, otherwise form and hours side by side with the map underneath. |
| **Phone** | width < 600 | The phone mockup. The scene is 390×340 design pixels scaled to the width, the panel overlaps its last 18 pixels, and the nav is fixed at the bottom. |

At 1366×650 the Add button must be visible without scrolling. No text goes below 14 px except the sign on phones, which may go to 12 px.

Pad the page so the phone nav never covers a focused field or the end of the page.

### Laptop measurements (design pixels; the mockup has the rest)

| Part | Box |
|---|---|
| Vanishing point | 740, 356 |
| Header | x 48 to 1392, y 20 to 68 |
| Headline | 48, 96, 480 wide; Barlow Condensed 700, 86/.88 |
| Sign text | 1000, 96, 392×222; Overpass 600, 29/43 |
| Glass | 23, 597, 1394×326, radius 27 |
| Form / map / hours | x 56 (316 wide) / x 418 (636 wide) / x 1094 (292 wide) |

Phone: vanishing point 172, 250; headline 20, 22 at 44/.92; sign 184, 98, 192×84 at 14.5/21.5. The phone mockup shows no account menu: put a 44 px avatar button at the top right.

The map is `relief.webp` under an SVG with `viewBox="50 108 1370 564"`. Town labels show on laptop only.

### Colors and type

| Use | Value |
|---|---|
| Page, panel, text, muted | `#070b14`, `#0e1627`, `#eef3fb`, `#b3c0d6` |
| Lines, input borders | `rgba(140,165,215,.30)`, `#6e80a6` |
| Day hours and the route | `#f2558f` |
| Night hours | `#7f8cf5` |
| Main button | `linear-gradient(#ff78a6, #ea4884)`, text `#1a0610` |
| Links | `#ff8db4` |
| Good, fair, bad | `#76d8ae`, `#fbc568`, `#ff9288` (today's dark values) |

Barlow 400 to 700, Barlow Condensed 600 and 700, and Overpass 600 and 700, from Google Fonts as now. The CSP already allows it.

Pink and blue passed a color-blindness check on the dark surface. Never use color alone: the bars keep their text and the steppers keep their icons.

### Where each value comes from

| Element | Source |
|---|---|
| Headline | First of `NextStops`: "Raleigh", then "in 1 h 15 m" |
| Sign | `NextStops`, fewer rows near the end |
| Odometer | Credited hours and minutes. Not capped, so 72 h shows 72. |
| Under the odometer | "63 h recorded", only when recorded is more than credited |
| "21 h 30 m to go" | 3600 minus credited, not below 0 |
| This week | 10 h minus `LastDrive.RemainingHours`; draft shown in a dimmer pink |
| At night | Credited night, capped at 10 h; draft shown in a dimmer blue |
| Shields 10, 30, 45, 60 | Pink once credited hours reach them |
| Road test row | `appointmentSummary` cases: no date, passed, warnings, today, days left |
| Note under Add | The existing `.preview` text and `lastEntry` |

Use the short form ("1 h 15 m") on the headline, sign, odometer and hours column. Leave the form's text as it is ("1 h 30 min").

### States to handle and screenshot

| State | Shows |
|---|---|
| New driver, 0 h | "Hayesville in 1 h 20 m", no lamps, car at Murphy, form preset to 1 h of daytime |
| 60 h credited, night under 10 h | "You reached Manteo", then "2 h of night left" |
| 60 h and 10 h night | "You reached Manteo", sign shows Manteo, all shields pink, all lamps lit |
| Week full | Bar full; the form still saves, with the existing note |
| Recorded far above credited | 61 h recorded, 11 h credited: car near Brevard, with "61 h recorded" |
| Correction downward | Car moves back and lamps go out |
| Exact minutes | 1 h 2 min moves the car and odometer by exactly that |
| Older night above total, or no journal | No error; route drawn from credited totals |
| Long names | 25-character display name; "Hendersonville" at 1270 wide and at 320 wide |
| Images fail to load | Dark sky background; headline and dash still readable |

### Motion

After a successful save only, never on first load:

1. The car and pink line travel from old to new in 900 ms, and the odometer rolls with them.
2. Lamps fade up over 400 ms.
3. If the scene changes, load and `decode()` the new image, then cross-fade in 700 ms.
4. A newly reached shield brightens once.

While a draft is open, the map shows the stretch it would add at 60% pink, limited by the week's remaining credit. With reduced motion, every change is instant.

Keep a plain `data-minutes`, `data-draft`, `data-scene`, `data-lamps` and `data-ready` on `#road`, updated as each animation runs. The browser tests need them, as they use `data-houses` today.

## 7. Scenes

### Which scene shows when

Scenes change at a town, so arriving somewhere changes the view.

| Scene | From | To | Until it exists, use |
|---|---|---|---|
| `mountains` | 0, Murphy | 379, Highlands | ready |
| `blueridge` | 379 | 728, Hendersonville | `mountains` |
| `foothills` | 728 | 1268, Lenoir | ready |
| `farmland` | 1268 | 1800, Lexington | `foothills` |
| `pines` | 1800 | 2105, Siler City | `foothills` |
| `city` | 2105 | 2384, Raleigh | ready |
| `plain` | 2384 | 3009, Williamston | `coast` |
| `coast` | 3009 | 3600, Manteo | ready |

The mockup always shows the city because it has only one scene, so it still shows Raleigh at 41 h. The app should not.

Keep the table in Go. **Launch with the four that exist**, then add the other four in PR 4.

### Rendering

This needs a Mac with Apple silicon as written (`scene.py` uses Metal), the `uv` Python tool, and about 2 GB for Blender's Python package. `uv` is not installed on Daniel's Mac: ask before installing it, or use a temporary copy. Without that machine, do everything else first and ask Daniel to run this part.

```bash
cd design/on-the-road/render
sh setup.sh
# quick look, a few seconds each
sh run.sh region=coast view=desk pad=240 scale=.6 spp=48 lit=10 out=coast_desk_10
.venv/bin/python plates.py --lamp 10 coast_desk

# final, once per region
sh run.sh region=city view=desk pad=240 scale=2 spp=200 states=lamps out=city_desk
sh run.sh region=city view=phone scale=3 spp=160 states=lamps out=city_phone
.venv/bin/python plates.py city_desk city_phone
.venv/bin/python contrast.py 240
```

On the M5 Pro used for the mockup, one full-quality laptop frame took about two minutes. Four scenes at 11 lamp counts, laptop and phone, is therefore a few hours of unattended rendering. Run no more than two at once, in the background.

All four scenes were test-rendered at both sizes with these scripts at low quality. The full-quality 11-frame run has not been done, and `setup.sh` has not been run from a clean start.

Fix before the final render:

- **Mountains look like smooth domes.** Give `ridge()` more detail in the `mountains` branch, and layer longer ridgelines. The Blue Ridge should read as rows of ridges.
- **Foothills is too close to the city scene.** Enlarge the water tower and make the distant ridges visible.
- Keep landmarks left of x 990 on the laptop. The sign covers x 1000 to 1392.

The map needs no new rendering. `fetch-map-data.sh` rebuilds `route64.json` and `relief.webp` from the original sources if they ever need to change.

New scenes: `blueridge` (stone tunnel or overlook), `farmland` (barn, open fields), `pines` (tall pines close to the road, lake glint), `plain` (flat fields, big sky, grain bins). Every scene keeps the same camera, sign, lamps and dash, so text positions never move.

Contrast must stay at 3.0 or better for the headline and 4.5 or better for the sign, nav and glass text. In the test renders the worst values were 3.46 (headline, with its scrim) and 4.60 (sign).

### Files and loading

- Ship as `static/road/v1/{scene}-{desk|phone}-{0..10}.webp`, with an `@1x` laptop copy, plus `relief.webp`. **Never change a file in place:** new art goes in `v2`.
- Send `Cache-Control: public, max-age=31536000, immutable` for `/static/road/` only. The app sets no caching header today. Test that a missing file is still a plain 404 without it.
- Use `<picture>` so phones never download the laptop image. The server names image `lamps`, plus image `lamps + 1` on top at `opacity: partial` when there is a part hour.
- Mark the current scene `fetchpriority="high"`. Within 2 hours of a scene change, load the next one after the page is idle.
- Resize the map to 1280 wide before shipping it (355 KB becomes about 120 KB).

**What one visitor downloads.** Only the current scene at the current lamp count, plus the map. Never load the other scenes or lamp counts ahead of time, except the single next image described above.

| | Phone | Laptop |
|---|---|---|
| First visit: scene and map | about 200 KB | about 370 KB |
| Added when a night hour is part done | about 75 KB | about 250 KB |
| Opening the app again | 0, from the browser cache | 0 |
| After reaching a new scene or lamp | about 75 KB | about 250 KB |
| Limit for one page load, not counting the idle preload of a next scene | 350 KB | 700 KB |

These are estimates from the mockup art: 73 KB for a phone scene, and 195 KB for a laptop scene before the extra width. For comparison, the Three.js file that this design removes is 671 KB. Add a browser test that opens Today at both sizes, adds up the image bytes against the limit, and checks that no image for another scene was requested.

### Map credit

The route comes from OpenStreetMap, which requires credit. Put "Map data © OpenStreetMap contributors", linked to `https://www.openstreetmap.org/copyright`, in the page footer. The terrain comes from the public Terrain Tiles data set on AWS: check its attribution page and add what it asks for.

## 8. Favicon and app icon

The current icon is an orange tile from two designs ago. The new one is the pink route winding to a dusk horizon. It is finished in `icons/`, and was checked at 16 px on light and dark tabs and under round and square masks.

1. Copy `favicon.svg`, `pinned-tab.svg`, `favicon.ico`, `apple-touch-icon.png` and the three `icon-*.png` to `static/icons/`, and `permitpal-logo-mark.png` to `static/assets/`.
2. Replace `test-support/browser/render-icons.cjs` with the version here. The old one expects one `<rect>` and one `<path>`, so it breaks on this artwork. In the new version, change the logo-mark path back to `../assets/permitpal-logo-mark.png`, then run it to confirm that it works from its new location.
3. In `components.templ`: use `?v=3` on **every** icon URL, including `/favicon.ico` and `favicon.svg`, which have no version now. Browsers hold on to favicons for a long time. Set the `mask-icon` color to `#f2558f` and `theme-color` to `#070b14`.
4. In `site.webmanifest`: `?v=3` on the icons, and `#070b14` for `theme_color` and `background_color`.
5. `brand()` already uses `favicon.svg`, so the header and sign-in page update by themselves. Give it the same `?v=3`.

Ship this in PR 3 with the new screens, so the icon and the app change together. An icon already on someone's home screen may not update until they add it again.

## 9. Design brief for the other screens

These screens have no mockups. Design them, build them, and show Daniel screenshots. What each one contains and does is fixed by the app today. How it looks and is arranged is yours, within this brief.

### The idea

Today is the view through the windshield. Everything else is **the car's trip computer and the signs along the road**: calm, dark, exact, with one strong moment per screen. If a screen could belong to any dark dashboard app, it is not finished. If it needs a joke or a cartoon to feel like PermitPal, it has gone too far.

Two objects from Today carry the style across the app:

- **The highway shield** marks an hours milestone. Pink when reached, outlined when not.
- **The green road sign** marks a place or a date ahead. Overpass type, white border, 392×222 proportions on a laptop. Use it at most once per screen.

### Shared parts

| Part | Style |
|---|---|
| Section | `#070b14` background, content up to 1120 px wide, 72 px above and below on a laptop and 40 px on a phone |
| Section opening | Title in Barlow Condensed 700 at 44 px (34 on a phone) on the left. That screen's one key figure on the right in the same face at 64 px (44). Same position on all three screens. |
| Panel | `#0e1627`, 14 px radius, no border, 24 px padding (16 on a phone). Never a panel inside a panel. |
| Text | Barlow 17 px. Secondary text `#b3c0d6` at 15 px or larger. Sentence case. |
| Lists | Rows with hairline dividers `rgba(140,165,215,.30)`, not a grid of cards |
| Fields | 48 px tall, `rgba(150,175,225,.12)` fill, 1 px `#6e80a6` border, 6 px radius |
| Main button | The pink gradient. One per form. |
| Other buttons | 1 px `#6e80a6` outline, text `#eef3fb` |
| Links | `#ff8db4`, underlined inside sentences |
| Saved, warning, error | `#76d8ae`, `#fbc568`, `#ff9288`, always with an icon and words |
| Focus | 3 px `#ff8db4` outline, 3 px offset |
| Touch targets | At least 44 px |

Every text pair above measures at least 5:1. Pink means day hours, the route, and the main action. Blue means night. Do not use either one as decoration.

### Hours

**The driver asks:** how much counts, and will I finish in time?

- **Key figure:** credited hours, such as "38 h 30 m". When recorded hours are higher, say so in words directly below it, for example "41 h recorded. 2 h 30 m went over the weekly limit."
- **Order:** ready estimate, weekly chart, milestones, days since last drive, then the form for correcting totals and dates.
- **Ready estimate** (`#ready-estimate`) is one sentence with a large date: "On pace for March 14, 2027. Waiting on night hours." It has four forms: a pace date, a hold-end date, a hint when data is missing, and goals met. Read `estimateLabel`, `estimateHint` and `estimateNote`.
- **Weekly chart** is the main visual. Give it the full panel width instead of today's 640 px limit. Credited is `#f2558f`, credited night `#7f8cf5`, and logged but not credited is the same color at 35%. Draw the 10-hour line and label it. A week over the limit keeps its flag and its words. Keep the legend, the "Exact hours by week" table, the screen-reader table, and every sentence the tests check.
- **Milestones** are five shields in a row: 10, 30, 45, 60, and one in blue for 10 night hours. Under each: the date reached, "Before dates were recorded", or "Not yet". On a phone, use rows with the shield on the left. These follow recorded hours and Today's map follows credited hours, so a shield can be pink here first. Say "recorded" in the section's note.
- **Last drive** is one line normally, and a warning after 7 days.
- **Totals and dates** (`#progress-form`) comes last because it is for corrections. Total and night side by side, then the two dates side by side, then the notes. Keep all of the explanation text: it covers rules people get wrong.

### Skills

**The driver asks:** what should I practice next?

- **Key figure:** "6 of 17" with "mastered" after it. Caleb's list has 13 skills, so never hard-code 17.
- **Practice next** (`#practice-focus`) comes first: up to three skills as large links with their rating.
- **The checklist is one single-column list**, up to 760 px wide. At 1100 px and wider, "Practice next" sits beside it and stays in view. Do not split the list into two columns: the script reorders rows for "Recently mastered", and an open row needs the width.
- **A closed row:** skill name, then the rating as a colored dot with the word, and the date. The dot replaces the car icon in `skillSummary`. Unrated is a hollow dot.
- **An open row:** description, then Bad, Fair and Good as one three-part control, then date and notes, then Save skill. The selected part is filled with its color and uses `#0a1020` text. Clear rating is a quiet text button, away from Save.
- **Make mastery feel earned without noise.** On a save that reaches Good, the dot fills once over 300 ms. Nothing else moves.
- The whole row is the target for opening. Every open row stays open while another is saved.
- Keep "All skills" and "Recently mastered", the empty message, and the NCDMV note and link.

### Road test

**The driver asks:** when is it, and what is between me and it?

- **This is the screen for the green sign.** It is built in CSS (`#0b6a4b`, white border) and reads "Road test", the date, and the days left. It replaces the key figure here.
- The sign has five states: no date ("Set a date", linking to the date field), days left, one day, today, and date passed.
- **Warnings go directly under the sign**, in words, with the warning color. They tell a driver that the booked date will not work, so they must be the first thing seen after it. Keep `data-warning` and "Heads up:".
- **What's left** (`#whats-left`): the permit hold countdown, then the four requirements as plain rows. Do not draw checkboxes: the app does not track those four.
- **Readiness** (`#road-test-readiness`): hours left, then skills grouped by category, each linking to its field or skill. When a long list is left, show the groups in two columns on a laptop.
- **When ready**, the card becomes a short statement: "Ready", then "Credited hours and every skill are met." Use the good color. This is the moment the whole app leads to, so give it space.

### Sign-in

- **Background:** the coast at dusk with no sign and no dashboard, tested at laptop and phone shapes. The lamps are off: they light once you start driving.

```bash
sh run.sh region=coast view=strip scale=8 spp=160 lit=0 out=signin
.venv/bin/python grade.py signin      # writes work/out/signin.png
```

  Save it as WebP at 2560 px wide, plus a 1280 px copy for phones, in `static/road/v1/`. Fill the window with `object-fit: cover`.
- **Panel:** on a laptop, on the left at about 8% from the edge, so that the lighthouse stays visible on the right. On a phone, near the bottom, with the horizon above it. Panel color at 92% opacity.
- Logo, tagline, username, password, Sign in. Check the wrong-password message, a kept username, the "too many attempts" message, and a phone with the keyboard open.
- Keep `<html class="login-page">`, the `autofocus`, the field order, and the nonce script for the Tab key. Tests check all of them.

### Save-error page

`SaveError` appears when a save fails without JavaScript. Use the panel on the plain dark background, with the message first, then the form with the driver's entries still in it, then the "Discard edit" link. No picture.

### Check your own work

Look at each screen at all four sizes and ask:

- Is the driver's question answered in the first screenful?
- Is there exactly one strong moment?
- Do Today and this screen look like the same product side by side?
- With 0 hours and no ratings, does it still look finished and say what to do next?
- With everything complete, does it feel like an arrival?

If a screen fails one of these, fix it before taking the screenshots for Daniel.

## 10. Pull requests

Deploys start new copies of the app before stopping old ones, so for a short time a new page can ask an old copy for its files. **Ship files one deploy before the page that needs them, and keep old files one release after.**

| PR | Contains | Done when |
|---|---|---|
| **1. Route and images** | This folder; `internal/model/route.go` with tests; four scenes, the sign-in image and `relief.webp` in `static/road/v1/`; caching rule with tests | Nothing visible changes. The section 5 table passes. Images load with the long cache header. |
| **2. Styles and scripts** | `static/road.css`, `static/road.js`, `static/drive-form.js`, not used by any page yet | `make check-js` passes. Nothing visible changes. |
| **3. The switch** | All templates, favicon and manifest, sign-in, `dashboard.js` edits, browser tests, README | Screenshots of every screen approved by Daniel. Section 12 is complete. |
| **4. More scenes** | `blueridge`, `farmland`, `pines`, `plain`: images first, then the Go table in a second PR | Contrast passes for each. |
| **5. Clean-up**, one release after PR 3 | Delete `town.js`, `town-panel.js`, `instruments.js`, `static/vendor/three*`, `internal/ui/town.*`, `.town` and gauge CSS, unused images in `static/assets/` | No reference to any of them is left. |

Build PRs 2 and 3 together on one branch, then split the static files out for PR 2.

`road.css` is a new file so that pages from the previous release keep their styles. Load it from `pageHead` on every page, after `styles.css`. Define the dusk colors on `.road` and `.login-page`, using the existing token names (`--page-top`, `--surface`, `--ink` and so on) so the shared form styles pick them up, and set `color-scheme: dark`. `DashboardPage` and `SaveError` get `class="road"`. `drive-form.js` is `town-panel.js` without the sky toggle and house ticks. Keep the `permitpal:draft` event and the `has-instruments` class.

## 11. Tests to change

| File | Change |
|---|---|
| `internal/handler/town_test.go` | Becomes `road_test.go`: check `data-road` after a page load, a drive, a correction and a skill save, on both backends. A skill save no longer sends road state. |
| `internal/ui/pages_test.go` | `TestRequirementUpdateRefreshesReadyEstimate` still holds. Add `road-state` and `road-head` to the profile swap check. |
| `internal/ui/milestones_test.go` | Should pass unchanged. |
| `internal/server/static_test.go` | Icon URLs become `?v=3`, and the manifest icons with them. Remove the light and dark token test along with the light palette in PR 5. Add caching tests. |
| `internal/server/auth_test.go` | Should pass unchanged ("0.0 total hours", "Welcome back", 17 rows). |
| `dashboard_feedback_test.go` and `.cjs` | See below. |

In `dashboard_feedback.cjs`:

- `save-feedback` and `cumulative-limit`: keep as they are, except selectors for moved elements. These protect real data.
- `instruments`: replace `houses` and `ghosts` with `minutes` and `draft`. Keep the checks that a draft saves nothing, a failed save keeps the draft, and reduced motion does not animate. The `2 h / 10 h` text moves from the form to the hours column. Remove the `data-sky` checks.
- `minutes`: same swap of names; keep every dialog check.
- `town`: replace with `road`. Check the headline, sign rows, scene and lamp count; that sign text stays inside the sign at each layout; no sideways scroll at 320, 390, 667×375, 768, 1366×650, 1440×940 and 1920×1080; and that Add is on screen at 1366×650.
- `fallback`: block `road.js`, then block the images. Saving must work both times.
- `original-checklist`: keep the row checks for the 13-skill tracker and drop the car selection.

## 12. Before asking for approval

```bash
make templ check-js lint test build
npm ci --prefix test-support/browser
test-support/browser/node_modules/.bin/playwright install chromium
export PERMITPAL_PLAYWRIGHT_MODULE="$PWD/test-support/browser/node_modules/playwright"
export PERMITPAL_TEST_DATABASE_URL=...   # a disposable Postgres database
go test -race -count=1 -v ./internal/server -run '^TestDashboardSaveFeedbackInBrowser$'
```

- [ ] Both storage modes pass. Without `PERMITPAL_TEST_DATABASE_URL` the Postgres tests are skipped silently, so check that they ran.
- [ ] Every state in section 6 has a screenshot, on laptop and phone.
- [ ] A drive can be logged with the keyboard alone, with JavaScript off, and at 200% zoom.
- [ ] VoiceOver reads the headline, sign, hours and form in a sensible order. The scene and map each have one useful label.
- [ ] Reduced motion shows no movement.
- [ ] No CSP errors in the console.
- [ ] One page load stays within the image limits in section 7, and opening the app again downloads no images.
- [ ] Hours, Skills, Road test, sign-in and the save-error page each pass the questions at the end of section 9.
- [ ] The new icon shows in a browser tab in light and dark mode, and on a phone home screen.
- [ ] README updated: Dashboard, Dark colour scheme, Install to the home screen, the script list, and the CI scenario names. Use made-up driver names in screenshots.
