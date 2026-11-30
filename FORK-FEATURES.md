# Fork features

Read this before merging upstream. Every item must still work after the merge.

Branch: `main`. Base: `upstream/main` (junnam586/goguma).

Go tests cover the daemon items: `go test ./...`. Build the app with `macos/scripts/make-app.sh` (output `macos/build/goguma.app`).

Not fork features: `4e57ad4`, `843e855`, `de178b5`, `142e34a`, `14a8773` are upstream's own commits (notarization, advisory feed, blog), cherry-picked here with new SHAs. Merge `efbe85a` records upstream's originals as already merged.

## 1. No upstream promotion in the app

Removes the GitHub star ask, the author's LinkedIn credit and the mailing-list sign-up from the popover and Settings. LICENSE and copyright headers stay.

- Commits: `1afd4bc`
- Files: `macos/Sources/GogumaUI/Views/PopoverView.swift`, `SettingsWindowView.swift`
- Check: open the popover; no star, LinkedIn or mailing-list links. `grep -rn -i linkedin macos/Sources` prints nothing.

## 2. Restart button

"Restart" in the popover footer restarts the background service through `launchctl kickstart -k` and reports the result.

- Commits: `3337768`
- Files: `macos/Sources/GogumaUI/App/WindowCoordinator.swift`, `PopoverView.swift`
- Check: click Restart in the popover footer; the message row reports success and the popover reconnects.

## 3. Agents observed, not held, when `agent_hooks` is off

With `agent_hooks` off the hooks stay installed; agent sessions show in `status` as `agent_sessions` and the popover says "N agents are working · the Mac will still sleep". No hold is opened. Turning holding off converts current holds to sightings without resetting activity times. The gate shares the hold lock, and opening or renewing a hold removes the matching sighting in the same operation.

- Commits: `054fc63`, `7363f8b`, `1796c6e`
- Files: `internal/daemon/runhold.go`, `agenthooks.go`, `setconfig.go`, `internal/model/status.go`, `internal/cli/hookscmd.go`, `internal/paths/paths.go`, `macos/Sources/GogumaUI/Model/Models.swift`, `PopoverView.swift`
- Check: `go test ./internal/daemon/` (`agenthold_gate_test.go`, `agenthooks_test.go`). By hand: `goguma config set agent_hooks off`, start a Claude Code session, the popover shows the "will still sleep" line and `pmset -g` shows `SleepDisabled 0`.

## 4. Footer layout

Footer reads Jobs · Settings · Restart · Quit with labels on one line; CPU temperature moved above the controls.

- Commits: `1796c6e`
- Files: `PopoverView.swift`, `macos/Sources/GogumaUI/Theme.swift`
- Check: open the popover; no label breaks mid-word.

## 5. Menu bar mark: outline template, coloured while holding

The status item is a drawn outline template that follows the menu bar's light/dark tint, and turns a warm ink while sleep is held off.

- Commits: `1b8610a`, `a83bf8b`
- Files: `macos/Sources/GogumaUI/Views/SweetPotatoMark.swift`, `MarkProofSheet.swift`, `App/GogumaApp.swift`, `Theme.swift`
- Check: menu bar icon is a monochrome outline at rest; start Keep Awake and it turns coloured.

## 6. Paste and editing shortcuts in windows

Titled Edit and Window menus, and a local key monitor so ⌘V/⌘C/⌘X/⌘A/⌘Z reach text fields. Debug self-test: `GogumaUI --selftest-paste`.

- Commits: `59e920a`, `49a6c56`
- Files: `macos/Sources/GogumaUI/App/AppDelegate.swift`, `App/EditingKeys.swift`, `App/PasteSelfTest.swift`, `WindowCoordinator.swift`
- Check: Settings > Advanced, click the webhook field, ⌘V pastes.

## 7. Ice scene CPU fix

The empty-list ice scene draws at display rate instead of 8x, and pauses when not visible. Idle app CPU went from ~53% of a core to ~0%.

- Commits: `89491da`, `3ac306d`
- Files: `macos/Sources/GogumaUI/Views/IceScene.swift`, `IceSceneMotion.swift`
- Check: launch the app, leave the popover closed 30s, Activity Monitor shows goguma near 0% CPU.

## 8. Open at login

Settings > General > "Open goguma when I log in", via `SMAppService.mainApp`. Shows the live state, not a stored bool. General is a new tab, reachable even when the daemon is down.

- Commits: `473ca7f`
- Files: `SettingsWindowView.swift`, `macos/Sources/GogumaUI/App/LoginItem.swift`
- Check: turn it on; System Settings > General > Login Items lists goguma.

## 9. Real SDK version in the app binary

`make-app.sh` runs `vtool -set-build-version macos 14.0 27.0` before signing, so the app gets the macOS 26+ control design while still running on 14.

- Commits: `3bc7e7d`
- Files: `macos/scripts/make-app.sh`
- Check: after a build, `vtool -show-build macos/build/goguma.app/Contents/MacOS/*` shows `minos 14.0` and `sdk 27.0`.

## 10. Readable quiet text

`textTertiary` drops its extra 0.75 alpha so secondary text clears 4.5:1 on the macOS 26 glass popover.

- Commits: `d8a240e`
- Files: `Theme.swift`
- Check: `grep -n -A3 textTertiary macos/Sources/GogumaUI/Theme.swift` shows no `.opacity`.

## 11. Keep the screen awake too

Popover checkbox "Keep the screen awake too" (setting `keep_display_awake`, off by default). During a manual Keep Awake it also holds a display-sleep assertion, released whenever the hold ends.

- Commits: `cee569b`
- Files: `internal/daemon/keepawake.go`, `hold.go`, `setconfig.go`, `internal/config/config.go`, `internal/power/platform_darwin.go`, `PopoverView.swift`, `StatusStore.swift`
- Check: `go test ./internal/daemon/ -run KeepDisplay` and `go test ./internal/power/`. By hand: tick it, start Keep Awake, `pmset -g assertions` lists `PreventUserIdleDisplaySleep`.

## 12. Wrangler cache not tracked (security)

`site/.wrangler/` is gitignored and its two cache files removed; they carried a Cloudflare account id. Upstream still tracks them, so a merge can add them back.

- Commits: `07828fa`
- Files: `.gitignore`
- Check: `git ls-files site/.wrangler` prints nothing after the merge. If it lists files, `git rm --cached` them.

## 13. Add time to Keep Awake

`goguma awake +30m` adds to the current window (or starts one from now); plain `goguma awake 30m` still replaces it. The total is clamped to 12h from now, and the CLI says so. While Keep Awake runs, a "+" button beside Stop pops the same duration list as Keep Awake (`keepAwakeChoices`), each item adding that much (up to 12h). The Stop button shows a steady countdown: 15pt monospaced digits in a fixed width, coloured `awakeCountdown`: the menu bar's holding hue (`holdingInk`), shaded per appearance to reach 4.5:1 on the button (light `#8E4D16`, dark `#E7A062`). Sent as `extend` on the `keep_awake` request; `status --json` is unchanged.

- Commits: `0afe24a`
- Files: `internal/daemon/keepawake.go`, `handlers.go`, `internal/ipc/protocol.go`, `internal/cli/awake.go`, `awake_test.go`, `macos/Sources/GogumaUI/Model/Models.swift`, `IPC/DaemonClient.swift`, `Views/PopoverView.swift`, `Theme.swift`
- Restart the daemon after installing to enable add time: an older daemon does not advertise support, so the app hides "+" and the CLI refuses `+30m` rather than risking a shorter window.
- Check: `go test ./internal/daemon/ -run TestExtendKeepAwake` and `go test ./internal/cli/ -run TestParseAwakeArg`. By hand: `goguma awake 1m`, then `goguma awake +2m`; `goguma status --json` shows `keep_awake_until` 3m from the first call. In the popover, "+" lists the same durations as Keep Awake, prefixed "+", and picking one moves the deadline by that much; the countdown ticks without the button or the digits moving.

## 14. Optional controls follow daemon capabilities

Status adds a `capabilities` list without changing the schema version or any existing fields. `keep_awake_extend` permits add time; `keep_display_awake` permits the screen-awake checkbox. The app hides both unless the connected daemon advertises the corresponding capability. Missing capabilities mean no support, including when an old daemon is still running after upgrading the app. The CLI checks before sending an extend request.

- Files: `internal/model/status.go`, `internal/daemon/handlers.go`, `internal/cli/awake.go`, `macos/Sources/GogumaUI/Model/Models.swift`, `Views/PopoverView.swift`
- Check: `go test ./internal/daemon/ ./internal/cli/` covers advertised capabilities and refusal without sending keep-awake to an old daemon. With an older daemon, neither control appears; with this daemon, both appear. Plain start/stop still work with either daemon.

## 15. Hook removals are remembered per harness

`hooks remove claude-code` opts out only Claude Code. `hooks install cursor` clears only Cursor's opt-out, leaving Claude Code out on the next daemon start. Bare remove opts out every known harness, including ones not installed yet. The old global `hooks-opted-out` marker means all harnesses opted out and is migrated to a JSON list on the next install/remove.

- Files: `internal/cli/hookscmd.go`, `internal/daemon/agenthooks.go`, `internal/config/hookoptout.go`, `internal/paths/paths.go`
- Check: `go test ./internal/config/ ./internal/cli/ ./internal/daemon/` covers targeted remove/install, bare remove, legacy migration and selective daemon repair. Removing one harness must not stop repair of another.

