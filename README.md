# Mimic

**Record once. Replay anywhere.**

A macro recorder with a liquid-glass interface. It comes in two halves: a Windows
recorder that captures your real keyboard and mouse, and a browser UI where you
shape the look, rebind the triggers, keep it always-on-top and share macros.

![The Mimic interface](docs/ui-app.png)

## What's in the box

| | |
|---|---|
| `dist/mimic.exe` | Windows recorder **with the glass interface embedded** — global capture, exact-speed replay, saves `macro.json` |
| `ui/` | The liquid-glass interface (HTML/CSS/JS, no dependencies, no build step) |
| `tools/icon/` | Generates `icon.png` + `icon.ico` (pure Go, no image libraries) |

## The Windows recorder

- **The interface ships inside the exe.** On launch it serves the embedded `ui/`
  on a loopback port and opens it in an Edge/Chrome app window — frameless, no
  tabs, no address bar — so the download *is* the themed app. Its Record, Play,
  Stop, Save, Load, Clear and Repeat controls drive the real recorder through a
  small JSON API, and the step list shows the events actually captured. Edge
  comes with Windows 10/11; Chrome works too. `mimic.exe --no-ui` starts only the
  plain window.
- Global low-level hooks capture **every key and mouse move, click and scroll**,
  with recorded timing — not just events inside its own window.
- Replay through `SendInput`, mapped across the full virtual desktop, so
  multi-monitor macros land where you recorded them.
- Hotkeys: **F9** record / stop, **F10** play. Repeat count is on the panel.
- **A library of macros, not just one.** Each macro is its own readable JSON
  file in `macros/` next to the exe (`%AppData%\Mimic\macros` when that folder
  isn't writable). The panel's macro menu lists every one of them with its step
  count and length — click a macro to open it, rename or delete it from the row,
  and “New macro” starts a fresh capture. An existing single `macro.json` is
  imported once as “First macro”.
- Run as administrator if you're automating an elevated window.

### Build it

```bash
./build.sh            # dist/mimic.exe  (GUI, icon embedded)
./build.sh --debug    # dist/mimic-debug.exe (console, prints startup errors)
```

Requires Go, cross-compiles from Linux or macOS (no cgo). For the embedded icon,
install the resource packer once: `go install github.com/akavel/rsrc@latest`.

## The interface

```bash
python3 -m http.server 3000 -d ui   # then open http://localhost:3000
```

![Settings and themes](docs/ui-settings.png)

- **Liquid glass** — layered backdrop blur, a refractive 1px rim, cursor-tracked
  specular highlights and a colour field behind the panel to bend.
- **Five themes** plus **custom theme creation**: pick three glow colours and a
  base, live preview, saved locally and carried in share links.
- **Paid plans** for custom themes — **€1 per 3 months** or **€10 lifetime** —
  sold as license keys and **verified online**: the buyer pays at the store,
  pastes the key, and `worker/index.js` checks it with the store before
  anything unlocks. The key is re-checked at most once a day: a renewal extends
  the pass, and a refunded or charged-back purchase loses access. With no
  product ids configured there is nothing to sell, so the paywall offers a
  labelled demo unlock instead.
- **Rebindable trigger keys** with conflict detection.
- **Always on top** via a Document Picture-in-Picture window that keeps working
  while floating.
- **Share links** that pack the theme, trigger keys and captured steps into a URL.
- Everything persists in `localStorage`.

![Paywall](docs/ui-paywall.png)

## Selling the custom themes

The buyer pays at a store that issues license keys, and the key is verified
server-side before anything unlocks. That is the only way to check "did this
person pay": a URL parameter can be typed by anybody, and a personal PayPal
transfer has no object an API can look up.

To switch it on — all of it is deployment configuration, nothing to edit in the
source:

1. Create the two products in a store that issues license keys per purchase
   (Gumroad, Lemon Squeezy and Paddle all do; the Worker implements Gumroad).
2. On the deployment set `GUMROAD_PRODUCT_LIFETIME`, `GUMROAD_PRODUCT_QUARTERLY`,
   `CHECKOUT_LIFETIME_URL` and `CHECKOUT_QUARTERLY_URL`.
3. Point each product's post-purchase link back at the app with the store's key
   placeholder, so the buyer arrives already unlocked instead of copying a key:
   Gumroad uses `https://<your site>/?key=__license_key__`, Lemon Squeezy uses
   `https://<your site>/?license_key=[license_key]`.
4. Deploy with `sites.json`: it serves `ui/` and adds `GET /api/store` and
   `POST /api/redeem`.

### Selling with PayPal instead

Set `PAYPAL_ME` on the deployment — the name from your `paypal.me` link — and the
paywall's two buttons pay straight into that account. No store account, no
merchant onboarding, no bank details anywhere.

PayPal.Me cannot tell an app that money arrived, so the buyer pastes the
transaction ID from their receipt instead. `POST /api/claim` records it once in
D1 (the `claims` table), so one receipt unlocks one copy, and the seller can undo
a receipt that never became money:

    curl -X POST https://<site>/api/revoke -H 'x-admin-token: <ADMIN_TOKEN>' \
         -d '{"txn":"8AB12345CD678901E"}'

That is the honest shape of a personal PayPal transfer: the app records the
claim, and the account holder is the one who can confirm it. Refunds are manual.

## Updating

The Version row in settings asks GitHub for the newest release. In the exe the
button downloads that release's `dist/mimic.exe`, checks it starts with `MZ`,
writes a small swap script, and exits so the script can replace the running exe
and launch it again — Windows will not overwrite a running binary. The hosted
panel has no build to compare, so there the button opens the release page.

`MIMIC_STORE` points the licence calls at another deployment and
`MIMIC_VERSION` stamps a version for a build before its tag exists; `build.sh`
uses the newest git tag otherwise.

The panel reads its checkout links from `GET /api/store`, which answers
`{"quarterly": "…", "lifetime": "…", "configured": true|false}`. `configured`
is what hides the demo unlock once keys can actually be checked, so a live store
never hands out the paid feature for free. A buyer who returns with `?key=` or
`?license_key=` is redeemed on load and the key is stripped out of the address
bar before anything else runs; if it doesn't verify, the paywall opens with the
reason.

`POST /api/redeem` takes `{"key": "…"}` and answers
`{"plan": "lifetime" | "quarterly", "expiresAt": "…"}`, or an error: **403**
for a refunded, charged-back or finished purchase, **404** for a key that isn't
Mimic's, **502** when the store doesn't answer, **503** when no product ids are
configured. The store is queried with `increment_uses_count=false`, so checking
never burns one of the buyer's uses.

**What a pass means.** Lifetime lasts while the purchase stands. A quarterly
pass ends on the subscription's own end date when the store reports one;
otherwise it lasts 92 days from redemption, which is what a cancelled
subscription that still has paid-for time left falls back to — a cancellation
never cuts a period short. Access is re-checked at most once a day while the
page is open: a renewal pushes the end date out, and a refund or chargeback ends
access on the next check. If the store can't be reached, nothing changes and the
device keeps what it already had.



## Status

The interface is tested in a real browser: capture state, themes, custom theme
create/edit/delete, persistence across reloads, share link round-trips, the
paywall paths and the always-on-top window were each exercised end to end.

The Windows executable compiles cleanly to a 64-bit PE GUI binary but **has not
been run on Windows by its author** — it was built on Linux, so treat the window,
the embedded server and the browser launch as untested until you try them. The
interface half is tested separately: the loopback server (static assets, state,
actions, refusals) has automated checks that pass, and the panel was driven in a
real browser against that API. If the exe misbehaves, `./build.sh --debug`
produces a console build that prints any startup error.

Known limits: simulated mouse input is ignored by games using raw input or
anti-cheat; elevated windows ignore input from a non-elevated process; a paid
key is verified against the store online, but the result is kept in the
browser, so anyone who edits `localStorage` can still unlock — the licence check
decides whether money changed hands, not whether a determined user can cheat.

## Support

If Mimic saves you some clicking, you can [buy me a coffee](https://buymeacoffee.com/voidxr)
— the same link sits in the interface footer.

## Layout

```
main.go  winapi.go  ui.go     window, controls, message loop
record.go  play.go            hooks + SendInput replay
macro.go                      JSON save / load
ui/                           the liquid-glass interface (embedded in the exe)
bridge.go                     serves ui/ on loopback, opens the app window
internal/uiweb/               that server + JSON API, pure Go, testable anywhere
internal/macrolib/            the macro library: one file per macro, no Win32
worker/index.js               license check endpoint (POST /api/redeem)
sites.json                    deploy manifest (worker + ui/ as static assets)
tools/icon/                   icon generator
build.sh                      cross-compile script
```
