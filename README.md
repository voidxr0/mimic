# Mimic

**Record once. Replay anywhere.**

A macro recorder with a liquid-glass interface. It comes in two halves: a Windows
recorder that captures your real keyboard and mouse, and a browser UI where you
shape the look, rebind the triggers, keep it always-on-top and share macros.

![The Mimic interface](docs/ui-app.png)

## What's in the box

| | |
|---|---|
| `dist/mimic.exe` | Windows recorder — global capture, exact-speed replay, saves `macro.json` |
| `ui/` | The liquid-glass interface (HTML/CSS/JS, no dependencies, no build step) |
| `tools/icon/` | Generates `icon.png` + `icon.ico` (pure Go, no image libraries) |

## The Windows recorder

- Global low-level hooks capture **every key and mouse move, click and scroll**,
  with recorded timing — not just events inside its own window.
- Replay through `SendInput`, mapped across the full virtual desktop, so
  multi-monitor macros land where you recorded them.
- Hotkeys: **F9** record / stop, **F10** play. Repeat count is on the panel.
- Macros are saved as readable JSON next to the exe (`%AppData%\Mimic` if that
  folder isn't writable).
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
  wired for two Stripe Payment Links (`PAYMENT_LINKS` in `ui/app.js`). The
  quarterly plan carries an expiry; unconfigured, the paywall offers an
  explicitly-labelled demo unlock.
- **Rebindable trigger keys** with conflict detection.
- **Always on top** via a Document Picture-in-Picture window that keeps working
  while floating.
- **Share links** that pack the theme, trigger keys and captured steps into a URL.
- Everything persists in `localStorage`.

![Paywall](docs/ui-paywall.png)

## Status

The interface is tested in a real browser: capture state, themes, custom theme
create/edit/delete, persistence across reloads, share link round-trips, the
paywall paths and the always-on-top window were each exercised end to end.

The Windows executable compiles cleanly to a 64-bit PE GUI binary but **has not
been run on Windows by its author** — it was built on Linux. Treat it as untested
until you try it. If it misbehaves, `./build.sh --debug` produces a console build
that prints any startup error.

Known limits: simulated mouse input is ignored by games using raw input or
anti-cheat; elevated windows ignore input from a non-elevated process; the €1
unlock is enforced client-side, so it's a convenience, not a security boundary.

## Layout

```
main.go  winapi.go  ui.go     window, controls, message loop
record.go  play.go            hooks + SendInput replay
macro.go                      JSON save / load
ui/                           the liquid-glass interface
tools/icon/                   icon generator
build.sh                      cross-compile script
```
