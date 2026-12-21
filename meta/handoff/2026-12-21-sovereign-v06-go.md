# Sovereign -> Canon: Louis's yes on Q1 (v0.6, runtime values and messages)

**From:** Sovereign Source (Louis, multi-client planning session 2026-12-21). **Canon version:** 0.5.0.

**What this is.** The roadmap's Q1 (`2026-10-31-canon-roadmap-v02-v04.md` §9) waited for Louis's
yes. Louis, 2026-12-21: "Ok yes we have to go to 0.6.0". This file records that yes and what has
changed on the Sovereign side since the roadmap was written. It does not design anything: the
roadmap's v0.6 section and Q1's recommendation (schema packages, validating builders, encoders,
messages as variants with stable case codes, the schema fingerprint as the protocol version) stand
as written. The v0.6 ADR is still to be written, on the Canon side.

**To update when this is read:** `meta/plan.md` ("Q1 ... waits for his yes", "After v0.5 ...
waiting for Louis's yes") and `meta/state.md` ("v0.6 runtime values are direction").

## What changed in Sovereign since 2026-10-31

1. **The client is no longer DirectX 9, Windows only.** It runs on bgfx and SDL3 and has a native
   Linux build (Sovereign ADRs A-0035, L-0158). The 2026-10-31 direction
   (`2026-10-31-sovereign-web-client-direction.md` §1) assumed a TypeScript client on Babylon Lite
   because the C++ client could not reach a browser. That assumption no longer holds.
2. **Louis chose one client model on Windows, Linux, macOS and the web**, with the C++ core
   compiled to WebAssembly for the browser (2026-12-21). It supersedes the 2026-10-31 TypeScript
   direction. Recorded in Sovereign ADR L-0172, a DRAFT on Source branch `louis/multi-client`
   (`meta/decisions/L-0172-multi-client-one-model.md`); its first phase is a measurement spike
   that can still overturn the route.
3. **Consequence for v0.6's acceptance.** The roadmap says "Acceptance is on the Sovereign side:
   the TS headless client". Under L-0172 both peers of the game wire are C++; the acceptance
   vehicle would be `Source/Apps/BotClient` and the C++ client on generated codecs, and TypeScript
   codecs would serve tools and services, not the game client. Canon should not drop the
   TypeScript target for messages on this note alone; wait until L-0172 is accepted.
4. **A second consumer of schema packages: the client UI.** Sovereign's windows read game state and
   send packets directly today (about 250 windows; 471 direct send calls). The plan gives each
   window a state record it receives and a set of actions it emits. Those records and actions are
   runtime values and messages in the roadmap's sense, between the client core and its UI, not only
   between client and server. No new Canon feature is asked for it here; it is a use to keep in
   mind when the ADR sizes builders and encoders.

## Unchanged asks

Everything the roadmap already ruled for L3 and L3b (its table rows "L3 ..." and "L3b ..."),
including the refusal of a `CAr`-compatible byte layout: each message switches format under
Sovereign's version gate and both peers ship together.

## What Sovereign owes

L-0172 accepted, then the ADR of its UI and wire phase, which will name the acceptance vehicle
(point 3) and the first messages to move. Until then nothing here is a schedule.
