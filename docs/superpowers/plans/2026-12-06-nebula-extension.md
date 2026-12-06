# Nebula Extension Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let the NanoKVM join the owner's Nebula mesh from a Settings → Nebula page (install, paste config, start/stop, boot toggle, status), plus a `nebula-tui export-nanokvm` generator in `/etc/nixos`.

**Architecture:** A new `service/extensions/nebula` Go package mirroring the Tailscale extension (download official riscv64 binary, BusyBox init script, gin routes behind a new `nebula` permission), and a React settings page mirroring `settings/tailscale/`. Config is one opaque YAML validated with `nebula -test`; the key never leaves the device. The generator reuses nebula-tui's `export-haos` machinery.

**Tech Stack:** Go 1.25 + gin + `gopkg.in/yaml.v3` (already in `go.mod`); React + antd + react-i18next (pnpm); BusyBox sh; Python 3 (nebula-tui) + Nix.

**Spec:** `docs/superpowers/specs/2026-12-06-nebula-extension-design.md` (fork repo)

**Repos:** fork = `~/Projects/NanoKVM` (branch `feat/nebula` off `main`); nix = `/etc/nixos` (branch `feat/nanokvm-nebula` off `origin/main`, created with `git switch -c feat/nanokvm-nebula origin/main` in its own Bash call; commit with `--no-gpg-sign`; never commit to `main`).

**Toolchain:** no Go/Node on PATH. Use `nix shell nixpkgs#go -c …` and `nix shell nixpkgs#nodejs nixpkgs#pnpm -c …`. Use `git+file:///etc/nixos` for nix eval/build of the nix repo.

## Global Constraints

- Binary URL: `https://github.com/slackhq/nebula/releases/latest/download/nebula-linux-riscv64.tar.gz`; install only `nebula` to `/usr/sbin/nebula`, mode 0755. Unpinned, no checksum.
- Config path `/etc/nebula/config.yml`, mode 0600. Pidfile `/var/run/nebula.pid`.
- Init script source `/kvmapp/system/init.d/S98nebula` (repo `kvmapp/system/init.d/S98nebula`), active copy `/etc/init.d/S98nebula`; "start at boot" == active copy exists.
- `GOMEMLIMIT=75MiB` hardcoded in `S98nebula`; never touch `/etc/kvm/GOMEMLIMIT`.
- The raw config / host key is never returned by any endpoint and never logged.
- `POST /nebula/config` does not police `firewall.inbound` (owner decision).
- Default tun device name `nebula1`.
- Overlay IP for the KVM: `10.1.1.20`; `lib/network` entry has `nebula` only, no `lan`.
- Generated config inbound: ICMP any + TCP 22, 80, 443 from `host: any`; `listen.port: 0`; `tun.dev: nebula1`.
- Tailscale extension behaviour unchanged.
- i18n: real strings in `en.ts`; the other 23 locales get the same English strings.
- No `scripts/ready-check.sh` in `/etc/nixos` (owner said not to); use scoped eval/checks.

## Review Focus

1. **Pasted config with Windows line endings / trailing whitespace / BOM** — `nebula -test` decides; save exactly what passed. Test: `TestValidateConfig_CRLF` in Task 3 (fake nebula records the file; assert bytes saved == bytes tested).
2. **Saving a new config while Nebula is running** — must restart so the new cert takes effect; when stopped, must not start it. Test: `TestSaveConfig_RestartsOnlyWhenRunning` in Task 4.
3. **`-test` error echoing secrets / huge output** — error returned to UI is capped at 2 KiB and never contains a line with `PRIVATE KEY`. Test: `TestValidateConfig_ErrorRedacted` in Task 3.
4. **Config with no `lighthouse.hosts` or custom `tun.dev`** — status must not crash; `lighthouseReachable=false`, IP read from the configured device. Test: `TestParseSummary_Defaults` / `TestParseSummary_CustomDev` in Task 3.
5. **Uninstall while boot toggle is on** — removes `/etc/init.d/S98nebula` too, so the next boot doesn't run a missing binary. Test: `TestUninstall_RemovesEverything` in Task 4.

---

### Task 1: nix-config — overlay IP + `nebula-tui export-nanokvm`

**Files:**
- Modify: `/etc/nixos/lib/network/default.nix` (after the `allyx` entry ~line 218)
- Modify: `/etc/nixos/packages/system/nebula-tui/app.py` (`_build_haos_config` ~2286, `cmd_export_haos` ~2349, argparse ~2457)
- Test: `/etc/nixos/packages/system/nebula-tui/test_app.py`

**Interfaces:**
- Produces: CLI `nebula-tui export-nanokvm <host> [-o OUT]`; `app._build_nanokvm_config(ca_pem, cert_pem, key_pem, host, lighthouses) -> str`.

- [ ] **Step 1:** In the nix repo, `git switch -c feat/nanokvm-nebula origin/main` (own Bash call).
- [ ] **Step 2: Failing tests** in `test_app.py`, next to `test_haos_config`:

```python
def test_nanokvm_config(self):
    cert, key = self.sign("nanokvm", "10.1.1.20/24")
    text = app._build_nanokvm_config(self.ca_crt, cert, key, "nanokvm", self.lighthouses)
    self.check_config(text)
    cfg = yaml.safe_load(text)  # or the module's existing YAML loader
    self.assertEqual(cfg["tun"]["dev"], "nebula1")
    self.assertEqual(cfg["listen"]["port"], 0)
    self.assertEqual(
        sorted((r["proto"], str(r["port"])) for r in cfg["firewall"]["inbound"]),
        [("icmp", "any"), ("tcp", "22"), ("tcp", "443"), ("tcp", "80")])
    self.assertIn("BEGIN NEBULA", cfg["pki"]["cert"])
```

Also add `app._build_nanokvm_config(...)` to `test_real_registry_configs`' `check_config` calls. If `yaml` isn't importable in the test env, assert on the text instead (`"port: 0"`, each inbound rule block).

- [ ] **Step 3:** Run `nix build git+file:///etc/nixos#checks.x86_64-linux.nebula-tui -L` — expect FAIL (`_build_nanokvm_config` missing).
- [ ] **Step 4: Implement.** Factor the shared body of `_build_haos_config` into a helper taking `header`, `listen_port`, `inbound` (list of rule dicts/YAML text); `_build_haos_config` keeps byte-identical output (existing test guards it). Add `_build_nanokvm_config` with header comment explaining: paste into NanoKVM Settings → Nebula. Generalise `cmd_export_haos` into `_cmd_export(host, out, builder)` and add the `export-nanokvm` subparser + dispatch.
- [ ] **Step 5:** Add to `lib/network/default.nix`:

```nix
      # ---- Sipeed NanoKVM — KVM-over-IP (Buildroot, not NixOS) ----------
      # Joins the mesh via the fork's Settings → Nebula page; config from
      # `nebula-tui export-nanokvm nanokvm`. Inbound restricted to 22/80/443.
      nanokvm = {
        hostname = "nanokvm";
        nebula = "10.1.1.20";
      };
```

Verify no collision: `rg 'nebula = "10\.1\.1\.20"' lib/` → exactly one hit.
- [ ] **Step 6:** Run `nix build git+file:///etc/nixos#checks.x86_64-linux.nebula-tui -L` (PASS) and `nix eval git+file:///etc/nixos#nixosConfigurations.jallen-nas.config.system.build.toplevel.drvPath` (prints a path) and `nix fmt`.
- [ ] **Step 7: Commit** `git commit --no-gpg-sign -m "nebula-tui: export-nanokvm; reserve 10.1.1.20 for nanokvm"`.

---

### Task 2: fork — `S98nebula` init script

**Files:**
- Create: `kvmapp/system/init.d/S98nebula` (mode 0755)

**Interfaces:**
- Produces: `S98nebula start|stop|restart`, exit 0 on success, non-zero + message on stderr when `/usr/sbin/nebula` or `/etc/nebula/config.yml` is missing or `nebula -test` fails.

- [ ] **Step 1:** In the fork, `git switch -c feat/nebula`.
- [ ] **Step 2:** Write the script modelled on `kvmapp/system/init.d/S98tailscaled` (BusyBox `start-stop-daemon -S -b -m -p /var/run/nebula.pid -x /usr/sbin/nebula -- -config /etc/nebula/config.yml`, `export GOMEMLIMIT=75MiB`, `-K -p … ` for stop, `restart` = stop; sleep 1; start). Validate with `nebula -test -config …` before start.
- [ ] **Step 3: Verify:** `nix shell nixpkgs#shellcheck -c shellcheck -s sh kvmapp/system/init.d/S98nebula` → no errors; `sh kvmapp/system/init.d/S98nebula start` on this box (no binary) → non-zero exit with the "not found" message.
- [ ] **Step 4: Commit** `feat(nebula): add S98nebula init script`.

---

### Task 3: fork — config validation + summary (pure logic)

**Files:**
- Create: `server/service/extensions/nebula/config.go`
- Test: `server/service/extensions/nebula/config_test.go`

**Interfaces:**
- Produces (package `nebula`):
  - `var NebulaPath = "/usr/sbin/nebula"`, `var ConfigPath = "/etc/nebula/config.yml"` (vars so tests override)
  - `type Summary struct { TunDev string; Lighthouses []string }`
  - `func ParseSummary(yamlText []byte) (Summary, error)` — `tun.dev` (default `nebula1`), `lighthouse.hosts`
  - `func ValidateConfig(yamlText []byte) error` — writes to a 0600 temp file, runs `NebulaPath -test -config <tmp>`, removes it; on failure returns an error whose message is the combined output with any line containing `PRIVATE KEY` dropped and capped at 2048 bytes
  - `func SaveConfig(yamlText []byte) error` — `MkdirAll(dir, 0700)`, write atomically (temp + rename) with mode 0600

- [ ] **Step 1: Failing tests** (use `t.TempDir()`; fake nebula = a `#!/bin/sh` script written to the temp dir and assigned to `NebulaPath`):
  - `TestParseSummary_Defaults`: `"pki: {}\n"` → `Summary{TunDev:"nebula1", Lighthouses:nil}`, no error.
  - `TestParseSummary_CustomDev`: `tun: {dev: nk0}` + `lighthouse: {hosts: ["10.1.1.1","10.1.1.14"]}` → `TunDev "nk0"`, both IPs in order.
  - `TestParseSummary_Invalid`: `"::::"` → error.
  - `TestValidateConfig_OK`: fake exits 0 → nil; temp file gone afterwards.
  - `TestValidateConfig_ErrorRedacted`: fake prints `"-----BEGIN NEBULA X25519 PRIVATE KEY-----"` and 5000 `x`s, exits 1 → error, message lacks `PRIVATE KEY`, `len ≤ 2048`.
  - `TestValidateConfig_CRLF`: fake copies `$3` to `$TMP/seen`; input with `\r\n` and a BOM → bytes in `seen` == input.
  - `TestSaveConfig_Mode`: `ConfigPath` in temp dir → file content matches, mode `0600`.
- [ ] **Step 2:** `cd server && nix shell nixpkgs#go -c go test ./service/extensions/nebula/` → FAIL (undefined).
- [ ] **Step 3:** Implement `config.go` with `gopkg.in/yaml.v3`, `os/exec`.
- [ ] **Step 4:** Same command → PASS; `go vet ./service/extensions/nebula/` clean.
- [ ] **Step 5: Commit** `feat(nebula): config validation and summary`.

---

### Task 4: fork — service, install, status, routes, permission

**Files:**
- Create: `server/service/extensions/nebula/{install.go,cli.go,service.go,service_test.go}`
- Create: `server/proto/nebula.go`
- Modify: `server/router/extensions.go`, `server/authn/permissions.go` (+ its test if it enumerates the catalog)

**Interfaces:**
- Consumes: Task 3's `ValidateConfig`, `SaveConfig`, `ParseSummary`, `NebulaPath`, `ConfigPath`; Task 2's script contract.
- Produces (JSON, used by Task 5):
  - `proto.GetNebulaStatusRsp{ Installed bool "installed"; Configured bool "configured"; Running bool "running"; Autostart bool "autostart"; IP string "ip"; LighthouseReachable bool "lighthouseReachable"; Version string "version" }`
  - `proto.SetNebulaConfigReq{ Config string "config" binding:"required" }`
  - `proto.SetNebulaAutostartReq{ Enabled bool "enabled" }`
  - `proto.GetNebulaConfigRsp{ Exists bool "exists"; Lighthouses []string "lighthouses" }`
  - Routes (group `/api/extensions`, `CheckToken` + `RequirePermission(authn.PermNebula)`): `POST /nebula/install`, `POST /nebula/uninstall`, `GET /nebula/status`, `GET /nebula/config`, `POST /nebula/config`, `POST /nebula/start`, `POST /nebula/stop`, `POST /nebula/restart`, `POST /nebula/autostart`.
  - `authn.PermNebula Permission = "nebula"`, catalog entry `Group: GroupServices, Risk: RiskInfo, Implies: [PermConsoleView]`.
  - Error convention: `rsp.ErrRsp(c, -1, "<short msg>")`; `POST /nebula/config` validation failure → `rsp.ErrRsp(c, -2, <redacted -test output>)`.

- [ ] **Step 1: Failing tests** in `service_test.go`. Make side effects injectable: package vars `ScriptPath`, `ScriptBackupPath`, `PidPath`, and `var runScript = func(action string) error` (default runs `sh ScriptPath action`), `var isRunning = func() bool` (default: pidfile → `/proc/<pid>` exists).
  - `TestSaveConfig_RestartsOnlyWhenRunning`: with `isRunning` → true, a valid POST calls `runScript("restart")` once; with false, never.
  - `TestSetConfig_InvalidReturnsCode2`: fake nebula exits 1 → JSON `code == -2`, config file not written.
  - `TestGetConfig_NeverReturnsKey`: saved config containing `PRIVATE KEY` → response body lacks `PRIVATE KEY` and `pki`.
  - `TestAutostart_TogglesScriptCopy`: enabled → `ScriptPath` exists (copied from `ScriptBackupPath`); disabled → removed; `runScript` not called.
  - `TestUninstall_RemovesEverything`: binary, `ScriptPath`, config dir all gone; `runScript("stop")` called.
  - Use `httptest` + `gin.CreateTestContext`.
- [ ] **Step 2:** `go test ./service/extensions/nebula/` → FAIL.
- [ ] **Step 3: Implement.**
  - `install.go`: mirror `tailscale/install.go` with the Global URL, `utils.UnTarGz` / `utils.MoveFile`, workspace `/root/.nebula` removed after. Install does not start.
  - `cli.go`: Start = ensure exec perm, `cp -f ScriptBackupPath ScriptPath`, `runScript("start")`; Stop/Restart via `runScript`.
  - `service.go`: handlers per Interfaces. Status: `IP` = first IPv4 of `net.InterfaceByName(summary.TunDev)` when running; `LighthouseReachable` = `ping -c1 -W2 <first lighthouse>` exit 0, only when running, cached 10 s; `Version` = first line of `nebula -version`.
  - Permission + router wiring; add a second `r.Group("/api/extensions").Use(CheckToken(), RequirePermission(authn.PermNebula))` so Tailscale's group is untouched.
- [ ] **Step 4:** `go test ./service/extensions/nebula/ ./authn/` → PASS; `go vet ./service/extensions/nebula/ ./authn/ ./proto/`.
- [ ] **Step 5: Whole-server compile.** Try `cd server && ./build.sh` (needs the riscv64 cross toolchain). If the toolchain isn't available, run `CGO_ENABLED=0 GOARCH=riscv64 go build ./service/extensions/nebula/ ./authn/ ./proto/` and `go build ./router/` natively if it links; record in the commit message/PR which of these ran.
- [ ] **Step 6: Commit** `feat(nebula): backend service, routes and permission`.

---

### Task 5: fork — Settings → Nebula page

**Files:**
- Create: `web/src/api/extensions/nebula.ts`, `web/src/components/icons/nebula.tsx`, `web/src/pages/desktop/menu/settings/nebula/{index.tsx,types.ts,header.tsx,install.tsx,config.tsx,run.tsx,uninstall.tsx}`
- Modify: `web/src/pages/desktop/menu/settings/index.tsx` (add after the `tailscale` entry), `web/src/api/auth.ts` (permission union `| 'nebula'`), `web/src/mocks/browser.ts` (catalog entry + mock `/api/extensions/nebula/*` handlers), `web/src/i18n/locales/*.ts` (24 files)

**Interfaces:**
- Consumes: Task 4 routes/JSON exactly.
- Produces: `export const Nebula = ({ setIsLocked }: { setIsLocked: (b: boolean) => void })`; `types.ts` `Status` = Task 4's `GetNebulaStatusRsp` fields (camelCase as in JSON).
- i18n keys (`en.ts`): `settings.nebula.{title, description, loading, install, installing, installFailed, uninstall, uninstallConfirm, configTitle, configHint, loadFile, save, replaceConfig, running, stopped, ip, lighthouse, lighthouseOk, lighthouseFail, version, start, stop, restart, autostart}` and `…permissions.nebula: 'Nebula'`, `…permissions.effectNebula: 'Joins this device to a Nebula mesh.'` (sibling of `effectTailscale`). Copy all into the other 23 locales verbatim.

- [ ] **Step 1:** API client mirroring `api/extensions/tailscale.ts` (`setConfig(config: string)`, `setAutostart(enabled: boolean)`, rest no-arg).
- [ ] **Step 2:** Page per spec "Web UI": states not-installed → install; installed && !configured → config editor; configured → status card + controls + boot switch + "Replace config" (empty textarea, never pre-filled) + uninstall (antd `Popconfirm`). Show `-test` error (code -2 `msg`) inline under the textarea in a monospace block. Poll `getStatus` every 3 s while mounted; `setIsLocked(true)` during install/uninstall like Tailscale.
- [ ] **Step 3:** Mocks: add handlers so `pnpm mocked` renders each state.
- [ ] **Step 4: Verify:** `cd web && nix shell nixpkgs#nodejs nixpkgs#pnpm -c sh -c 'pnpm install --frozen-lockfile && pnpm build && pnpm lint'` → exit 0. Then `pnpm mocked`, open Settings → Nebula with Playwright (deviceScaleFactor 1), screenshot not-installed, config-editor and running states; check no raw i18n keys render. Switch UI language to one non-English locale and confirm English text, not keys.
- [ ] **Step 5: Commit** `feat(nebula): settings page`.

---

### Hand-off (after Task 5)

- Push `feat/nebula` to the fork (`git push -u origin feat/nebula`) and open a draft PR against the fork's `main`; push `feat/nanokvm-nebula` and open a Gitea draft PR on `mjallen/nix-config`. Both bodies link each other.
- Put this device checklist in the fork PR:
  1. Owner: nebula-tui `A`, name `nanokvm`, IP `10.1.1.20`.
  2. `nebula-tui export-nanokvm nanokvm -o /tmp/nanokvm.yml`.
  3. Deploy the fork build to the KVM; Settings → Nebula → Install.
  4. Paste/upload `/tmp/nanokvm.yml` → Save (no error) → Start.
  5. Status shows IP `10.1.1.20`, lighthouse ✓.
  6. From an off-LAN mesh peer: `curl -kI https://10.1.1.20/` → HTTP response; `nc -zw3 10.1.1.20 8080` → fails.
  7. Reboot the KVM → back on the mesh without touching the UI. Toggle "Start at boot" off, reboot → stays off.
  8. `shred`/delete `/tmp/nanokvm.yml`.
