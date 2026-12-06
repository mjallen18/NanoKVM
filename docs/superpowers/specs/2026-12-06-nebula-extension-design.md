# Nebula extension for NanoKVM — design

Date: 2026-12-06
Repos: `mjallen18/NanoKVM` (fork, `~/Projects/NanoKVM`) and `mjallen/nix-config` (`/etc/nixos`)

## Intent

Reach the NanoKVM's web UI (and SSH) from off-LAN over the owner's existing
Nebula mesh (`10.1.1.0/24`, lighthouses pi5 `10.1.1.1` and pi4 `10.1.1.14`,
both relays, public endpoint `<domain>:4242`), the same way the stock firmware
offers Tailscale. Day-to-day it should feel like the Tailscale extension:
install from Settings, it comes up on boot, the page shows whether it's
connected and on which IP.

## Goals

- Settings → **Nebula** page: Install / Uninstall, Start / Stop / Restart,
  "start at boot" toggle, a config field (paste or upload one `config.yml`),
  and status (installed?, running?, overlay IP, lighthouse reachable?).
- Nebula survives reboots via an init script, exactly as Tailscale does.
- A one-command way, in `/etc/nixos`, to produce the KVM's `config.yml` from
  the existing secrets/lighthouse registry: `nebula-tui export-nanokvm <host>`.
- The KVM gets a reserved overlay IP in `lib/network`.

## Non-goals

- Generating or signing certs on the device, or any CA material on it beyond
  the CA *cert*.
- A form-based config editor (lighthouse fields, firewall rules). The config
  is one opaque YAML document; the generator owns its correctness.
- Baking Nebula into the firmware image / `kvmapp` bundle. It is downloaded at
  install time, like Tailscale.
- Upstreaming to sipeed (nice if it happens; not designed for).
- Making the KVM a NixOS host or giving it a Den aspect.

## Anti-goals (fails even if it "works")

- The KVM exposing anything over the overlay beyond ICMP + TCP 22/80/443.
  It is a remote keyboard/screen on other machines — highest-value target in
  the mesh. The generated config's inbound firewall is restricted even though
  the NixOS hosts use allow-all.
- The host key ever being returned by the API or rendered back into the page
  after it's saved, or logged.
- Breaking or changing the existing Tailscale extension's behaviour.

## Constraints

- Device: Sipeed NanoKVM, SG2002 RISC-V, Buildroot, BusyBox `sh`, small RAM
  (Tailscale extension sets `GOMEMLIMIT` via `/etc/kvm/GOMEMLIMIT`).
- Official build exists and was verified to resolve:
  `https://github.com/slackhq/nebula/releases/latest/download/nebula-linux-riscv64.tar.gz`
  (contains `nebula` and `nebula-cert`; only `nebula` is installed). Unpinned
  `latest`, no checksum, mirroring Tailscale *(design call)*.
- Nebula has no status CLI; status must be derived (process, interface, ping).
- Tailscale pattern to mirror:
  - `server/service/extensions/tailscale/{service,cli,install}.go`
  - init script shipped at `kvmapp/system/init.d/S98tailscaled`, copied to
    `/etc/init.d/` on Start (`ScriptBackupPath` → `ScriptPath`)
  - routes in `server/router/extensions.go`, proto types in `server/proto/`
  - permission `PermTailscale` in `server/authn/permissions.go`
  - UI in `web/src/pages/desktop/menu/settings/tailscale/`, API client in
    `web/src/api/extensions/tailscale.ts`, icon in `web/src/components/icons/`,
    registered in `settings/index.tsx`; strings in `web/src/i18n/locales/*.ts`
    (24 locales).

## Approaches considered

- **A. Full extension mirroring Tailscale (chosen).** UI page + backend +
  init script, config pasted as one YAML. Most work; the only option that
  matches the "like Tailscale" ask.
- **B. Install + init script only, config copied over SSH.** ~1/5 the work,
  no UI. Rejected: owner wants the Tailscale experience.
- **C. Bake into firmware image.** Rejected: the fork doesn't build images;
  updates ship as the `kvmapp` bundle.

## Design

### Device layout

| Path | What |
|---|---|
| `/usr/sbin/nebula` | binary (installed by the extension) |
| `/etc/nebula/config.yml` | the pasted config, mode `0600`, root |
| `/kvmapp/system/init.d/S98nebula` | shipped init script (source of truth) |
| `/etc/init.d/S98nebula` | copy, present only while "start at boot" is on |
| `/var/run/nebula.pid` | pidfile |

"Start at boot" = presence of `/etc/init.d/S98nebula` (Buildroot runs every
`S??*` script). Start copies it in (same as Tailscale); the toggle removes it
without stopping the running daemon. *Builder's call* whether Start always
re-enables boot (Tailscale-identical) or only the toggle does — pick the
Tailscale-identical behaviour unless it makes the toggle confusing.

### Init script `S98nebula`

`start|stop|restart` using `start-stop-daemon` with the pidfile, running
`/usr/sbin/nebula -config /etc/nebula/config.yml` in the background with
`GOMEMLIMIT=75MiB` hardcoded in `S98nebula` — **not** the shared `/etc/kvm/GOMEMLIMIT` file, which Tailscale's Uninstall deletes. *(design call)* Exit non-zero with a
message if the binary or config is missing. Validate before start with
`nebula -test -config …` so a bad config fails Start instead of crash-looping.

### Backend (`server/service/extensions/nebula/`)

Routes under the existing extensions group, gated by a new `PermNebula`
permission (admin implicitly holds it; same group/risk as `PermTailscale`):

| Route | Behaviour |
|---|---|
| `POST /nebula/install` | download + untar to a temp workspace, move `nebula` to `/usr/sbin`, `chmod 0755`; does **not** start (no config yet) |
| `POST /nebula/uninstall` | stop, remove binary, init script copy, and `/etc/nebula/` |
| `GET /nebula/status` | `{installed, configured, running, autostart, ip, lighthouseReachable, version}` |
| `POST /nebula/config` | body `{config: string}`; run `nebula -test` against a temp file first; on success write `/etc/nebula/config.yml` 0600 and restart if running; on failure return the `-test` error text (redact nothing needed — `-test` doesn't echo the key, but cap length) |
| `GET /nebula/config` | returns `{exists: bool, lighthouses: [...]}` parsed from the file — **never** the raw YAML or key. No `ip`: it lives only inside the Nebula cert (not X.509); status reads it from the tun device instead. *(design call)* |
| `POST /nebula/start` / `stop` / `restart` | via init script |
| `POST /nebula/autostart` | body `{enabled: bool}` |

Status derivation:
- `running`: pidfile process alive.
- `ip`: first IPv4 on the tun device named in the config (`tun.dev`, default
  `nebula1`) via `net.InterfaceByName`.
- `lighthouseReachable`: one ICMP ping (BusyBox `ping -c1 -W2`) to the first
  lighthouse overlay IP from `lighthouse.hosts`; only when running. Cheap
  enough per status poll; *builder's call* to cache for ~10 s.
- `version`: `nebula -version`.

YAML parsing for status: use a YAML lib if one is already in `go.mod`;
otherwise `gopkg.in/yaml.v3` (pure Go, fine on riscv64).

### Web UI (`settings/nebula/`)

Mirrors the Tailscale page's structure (header, install, running state):
- Not installed → Install button (spinner, error on failure).
- Installed, no config → config textarea + file picker ("Load file…"),
  Save. Show the `-test` error inline on failure.
- Configured → status card (Running/Stopped, overlay IP, lighthouse ✓/✗,
  version), Start/Stop/Restart, "Start at boot" switch, "Replace config"
  (opens the empty textarea again — never pre-filled), Uninstall (confirm).
- Poll status every few seconds while the page is open, like Tailscale.
- Icon: Nebula logo-ish simple SVG component next to the Tailscale one.
- i18n: real English strings in `en.ts`; other 23 locales get the English
  strings copied in (so nothing renders as a key). Translations are out of
  scope.
- Hidden unless the user holds `nebula` permission (`hasPermission('nebula')`).

### `/etc/nixos` side

1. `lib/network/default.nix`: add a `nanokvm` host entry with only
   `nebula = "10.1.1.20"` — no `lan`, like macbook/allyx *(design call)* (first free; builder verifies no collision with
   `rg 'nebula = "10.1.1.'`). This also lands it in the registry JSON so
   `nebula-tui doctor` cross-checks it.
2. `packages/system/nebula-tui/app.py`: add `export-nanokvm <host> [-o out]`,
   a sibling of `export-haos` sharing its decrypt/lighthouse code. Output
   differs only in: header comment/usage text, `tun.dev: nebula1`,
   `listen.port: 0` (client — random port, no forward needed), and inbound
   firewall = ICMP + TCP 22, 80, 443 from `host: any`. Add a test in
   `test_app.py` asserting the inbound rules and that the PEMs are inlined.
   *Builder's call*: factor the shared pieces out of `_build_haos_config`
   rather than copy-pasting the template.
3. Signing the cert is the owner's step in nebula-tui (`A`, host name
   `nanokvm`, IP `10.1.1.20`), not automated.

## Rollout / verification

Owner decisions (2026-12-06):
- Firewall: trust the generator. `POST /nebula/config` does **not** police
  `firewall.inbound`; the owner is the only one pasting configs.
- The owner signs the `nanokvm` cert (nebula-tui `A`, IP `10.1.1.20`) and
  runs the on-device steps. The build plan ends at a hand-off: everything
  builds, vets and passes tests, plus a written device checklist (below).
  Device-side fixes, if any, are a follow-up round.
- Target is the original RISC-V NanoKVM (this fork is of `sipeed/NanoKVM`,
  not the arm64 Pro).

- Fork: `go build` (and `go vet`) for the server; `pnpm build` (or the
  repo's web build) for the UI; deploy via the fork's usual update path.
- On device: install → paste config from `nebula-tui export-nanokvm nanokvm`
  → status shows `10.1.1.20` and lighthouse ✓ → from an off-LAN mesh peer,
  `curl -k https://10.1.1.20/` returns the UI; `nc -z 10.1.1.20 8080` (or any
  other port) is refused/dropped → reboot KVM, it comes back on the mesh.
- `/etc/nixos`: scoped eval of jallen-nas (registry change) + nebula-tui tests.
  No ready-check (owner said not to run it).

## Left to the builder

The calls marked *builder's call* above; Go package/function naming; exact UI
component composition; whether to share download/untar helpers with the
Tailscale package (`utils.UnTarGz`/`utils.MoveFile` already exist — use them).
