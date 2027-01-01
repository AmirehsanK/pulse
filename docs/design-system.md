# Pulse design system

Pulse monitors HTTP endpoints. Design the first release around three questions. Which service needs attention? What happened? When did Pulse last check?

The Go backend, Next.js and TypeScript frontend and [living guide](../web/app/design-system/) share one repository. [Start the web app](../README.md#run-the-web-app) to explore `/design-system`. The accompanying `pulse.html` is an offline prototype with sample data. It requires no server. It does not check endpoints or send notifications.

## 1. Principles and voice

- Start every monitor row with its name and a written status. Put the last check beside the result. Keep the last known state visible if the feed goes stale.
- Give each screen one primary action. In the monitor list use **Add monitor**. During an incident use **View incident**. Keep **Delete monitor** in the settings menu behind confirmation.
- Say what Pulse observed. “Checkout API returned HTTP 503 on three consecutive checks” is more useful than “Service broken.” Avoid claiming a root cause.
- Show a dash for unavailable latency. A timeout is not a zero-millisecond response. Keep operational timestamps in UTC with a visible zone and use tabular digits.
- Reserve bright color for actions and status. Pair every status with an icon and label. Keep the pulse mark for identity.

## 2. Foundations and token ownership

Use one dependency direction. Raw values live in primitives, semantic roles select a primitive per theme, and component aliases reference roles. For example, `--blue-700 → --action → --button-primary-bg`. Components never choose a color by its hex value. The [token files](../web/styles/tokens/) declare the raw values, theme roles and component aliases. Define each role at the root and at fixed theme boundaries so that cards can show different palettes on the same page. The header uses the system preference until a visitor saves Light or Dark. Choosing System removes the `pulse.theme` entry. With storage blocked, a selection lasts for the current document.

| Role | Light | Dark | Use |
| --- | --- | --- | --- |
| Canvas / surface | #F5F7FB / #FFFFFF | #0B1120 / #121C30 | Page / panels |
| Text / secondary | #101C33 / #50607A | #F2F6FF / #ADBCD4 | Headings / metadata |
| Action / on action | #214FD5 / #FFFFFF | #95B6FF / #0B1120 | Primary button, focus ring |
| Up | #09694D | #6CE4B6 | Successful probe |
| Degraded | #874600 | #FFCD80 | Failure streak below threshold |
| Down | #AE203C | #FF99AD | Confirmed outage |
| Unknown / paused | Secondary | Secondary | Distinct icons and labels |

Use the system sans stack and a Persian-capable fallback such as Tahoma. Reserve monospace for timestamps, hostnames, tokens and short values. Type sizes are 12, 14, 16, 20, 28 and 40 px. Use 4, 8, 12, 16, 24, 32 and 48 px spacing. Use 8 px corners on controls, 12 px on surfaces and pills for status. Keep interactive targets at least 44 px. Mirror navigation arrows in RTL. Keep logos, pulse traces and time-series direction stable.

## 3. Component inventory

| Layer | First release | Cases to demonstrate in both themes |
| --- | --- | --- |
| Icons | Check, warning, outage, pause, unknown, plus, search, next | 16 / 20 / 24 px, accessible button names, directional mirroring |
| Atoms | Button, icon button, input, select, checkbox, status badge | Rest, hover, pressed, focus, busy, disabled, invalid |
| Molecules | URL field with help, interval and timeout group, monitor summary, incident event | Long URL, required field, timeout ≥ interval, missing sample |
| Organisms | Create monitor form, monitor table, incident timeline | Sorting, keyboard actions, mobile cards, open and resolved incidents |
| Patterns | First run, loading, no matches, fetch failure, stale data, recovery | Each state names the problem and offers a relevant next step |

The [guide](../web/app/design-system/page.tsx) and [live list](../web/app/monitors/monitor-feed.tsx) share the [monitor row](../web/components/monitoring/monitor-row.tsx), [badge, button and field](../web/components/ui/). The guide uses generated OpenAPI snapshots of the same monitor, keyed by example name because they share an ID. The live list uses Go responses keyed by monitor ID. Keep polling and connection errors outside the row so an overdue check and a disconnected browser remain distinct.

The [monitor dialog](../web/app/monitors/monitor-dialog.tsx) shares fields and validation between creation and editing. Keep deletion outside the save form. Focus Cancel first in the confirmation dialog. Escape returns to Delete monitor and preserves the draft. After deletion, focus Add monitor because the original settings control is gone.

## 4. Go contract and display rules

The Go API owns status transitions. The worker reports observations. The notification process delivers queued alerts. The browser renders the API status and never increments counters itself. Use a documented HTTP contract and generate TypeScript types from it.

Example response from `GET /api/v1/monitors/{id}` for a 30-second interval and a threshold of three.

```json
{
  "id": "a171cd2b-f496-4901-afcc-7573a21c5b40",
  "name": "Checkout API",
  "url": "https://checkout.example.com/health",
  "status": "down",
  "interval_seconds": 30,
  "timeout_seconds": 5,
  "expected_status": 200,
  "failure_threshold": 3,
  "consecutive_failures": 3,
  "last_checked_at": "2026-01-01T12:01:30Z",
  "last_http_status": 503,
  "latency_ms": 86,
  "active_incident_id": "3594d957-e3b4-4a05-acf3-1ad9c4a99fd7",
  "stale": false
}
```

| API value | UI label | Transition |
| --- | --- | --- |
| unknown | Unknown | No completed check since creation or resume |
| up | Up | A successful check clears the streak and resolves any open incident |
| degraded | Degraded | At least one failure, still below the threshold |
| down | Down | Threshold reached. Open one incident and enqueue one opening alert |
| paused | Paused | User stopped checks. Preserve history and any open incident until a successful check |

Use nullable fields for missing observations. A network timeout has no HTTP status. Show a separate stale flag for enabled monitors when the last expected check is overdue by more than one interval plus the timeout. A disconnected dashboard must never turn every monitor red. Keep incident history separate from monitor state. Render recovery as an event.

## 5. Implementation order

Suggested repository layout

```text
cmd/{api,worker,notifier}/     Go entry points
internal/monitor/              status transitions and table-driven tests
contracts/openapi.yaml         enum, nullable fields and examples
web/app/design-system/         reference route and fixtures
web/styles/tokens/             primitives.css, semantic.css, components.css
web/components/ui/             generic controls
web/components/monitoring/     monitor rows, forms and timelines
web/app/monitors/              first product screen
docs/design-system.md          this plan
```

### PR 1 • Define the contract and foundations

- [x] Write the Go transition tests first. Exercise a threshold of one and a threshold of three. Replaying a job ID must not increment the streak twice.
- [x] Add [OpenAPI examples](../contracts/openapi.yaml) for all five states. Include a timeout, a first check both on time and overdue, and a stale last success.
- [x] Build the guide shell with anchor navigation, theme switch, paired previews and a Persian RTL fixture. Define the three token layers. Persist the theme preference only after explicit selection.

### PR 2 • Build the first usable screen

- [x] Share badges, buttons, fields and a responsive monitor row between the guide and live list.
- [x] Implement Add monitor with explicit labels, URL validation, positive intervals and a timeout shorter than the interval. Keep entered values after an API error.
- [x] Connect the list and form to the Go API. Create a test monitor against a controlled local fixture. Render Unknown until the first completed check.

### PR 3 • Prove the outage and recovery flow

- [x] Feed 200, 503, 503, 503, 503, 200 into the worker fixture. Expect Up, Degraded, Degraded, Down, Down, Up. Verify one incident and two queued notifications.
- [x] Show the timeline with first failure, detection and resolution timestamps. Label confirmed incident duration separately from first observed failure.
- [ ] Demonstrate the loading, empty, filtered-empty, stale and error views. Preserve the last successful data on refresh errors.

## 6. Release checklist

- [ ] Test keyboard-only use, focus return after dialogs, associated error messages, screen-reader status announcements and reduced motion.
- [ ] Aim for at least 4.5:1 for normal text and 3:1 for essential control boundaries and focus indicators. Check actual background pairs, including hover and invalid states. Treat the preview's sample as a starting point.
- [ ] Test 360, 768 and 1440 px, 200% zoom, both themes, and both directions. Use logical CSS properties. Isolate URLs, numbers and UTC timestamps with bidi markup. Localize human-readable text separately.
- [ ] Run Go tests, frontend type checks, automated accessibility checks and screenshot comparisons in CI. Review intentional visual changes alongside the guide.
- [ ] Each new component ships with its intended use, keyboard behavior, states and a real Pulse example. Record breaking token changes and replacements in the changelog.

### Dashboard verification

After the [web setup and build](../README.md), run `PULSE_ZOOM_TEST=1 npm run test:browser` from `web` with Google Chrome installed. The zoom test uses a disposable profile and verifies that a 1440 px window has a 720 CSS px viewport at 200%. Without the flag, the other browser checks still run in Playwright Chromium.

The suite scans the monitor list, invalid creation form, settings, delete confirmation, incident history and expanded Persian guide with axe in light and dark at 360, 768 and 1440 px. It checks overflow, 44 px targets and running animations with reduced motion requested. Computed foreground and background colors, including translucent badge fills, must reach 4.5:1 for text and 3:1 for essential control boundaries and focus rings. The tests include hovered actions and invalid fields.

Seven screenshots use intercepted responses and a fixed clock. Font rendering differs between macOS and Linux, so review the matching platform under `web/tests/screenshots`. For an intended change, inspect the actual image and any diff in `web/test-results` or the CI artifact `dashboard-screenshots` (retained for seven days). Check wrapping, outlines, timeline order and bidirectional text. Update only reviewed cases with `npm run test:browser -- visual.spec.ts -g 'test title' --update-snapshots=all` on the matching platform or copy the reviewed CI actual image to its expected filename. Rerun without update flags.

#### Manual release checks

Record the browser, OS, assistive technology and result in the release review. Automated checks of focus, live-region content and animation state cannot establish spoken output, reading order or perceived motion.

- [ ] Use Tab and Shift+Tab from Skip to content through the filters and actions. Verify focus stays visible at 200% zoom. Submit an empty Add monitor form and hear the error with the first invalid field. Escape should return to Add monitor.
- [ ] Open Settings and then Delete monitor. Check the confirmation announces the impact. Escape twice should return first to Delete monitor, then to Settings.
- [ ] With VoiceOver or NVDA and a disposable monitor, use Enter or Space to pause and resume. Listen for the monitor name and returned state once per change. Check that errors are announced and unchanged refreshes stay quiet.
- [ ] Read the incident timeline in order and expand both guide samples. Check Persian pronunciation, URL direction and UTC times. Inspect wrapping and focus rings in both themes.
- [ ] Enable reduced motion in the OS. Open and dismiss dialogs, refresh and navigate history. Check for distracting movement and verify that state changes remain clear.
