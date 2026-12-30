# Dashboard V1 checks

Required for local coordinators using the workflow dashboard proposal, including linked worktrees and headless sessions. No remote control, publishing or deployment. Test only local temporary repositories and synthetic events. Keep evidence private.

### NFR-DASH-001
D01, D02, D05. Concurrent writes from four worktrees must replay without duplicates or cross-story updates. Test interrupted writes, stale decisions, failed launches and restart. Preserve the verdict and revision.

### NFR-DASH-002
D03. Keyboard users must reach decisions and history. Check narrow and desktop widths at 360 and 1280 CSS pixels, one and four stories, escaped markup and missing evidence. No external assets.

Run `node --test dashboard_view.test.cjs` with Node.js, a resolvable
`playwright-core` and its matching Chromium already available. The test
serves synthetic snapshots through browser route interception and simulates
opt-in notifications. It checks keyboard reachability, layout overflow,
group boundaries, old CI visibility and notification counts. It does not
test screen reader output or operating system notification delivery.

### NFR-DASH-003
D04, D06, D07, D08. Test that changing environments clears deployment state and that a tag or intermediate merge cannot by itself prove publication or integration. Simulate idle, recovery, monitor stop and opt-out. Idle never means failed. Check strict old and new configs and read-only status. No agent process control or implicit approval.
