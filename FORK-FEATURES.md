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

With `agent_hooks` off the hooks stay installed; agent sessions show in `status` as `agent_sessions` and the popover says "N agents are working · the Mac will still sleep". No hold is opened. `goguma hooks remove` is remembered in `hooks-opted-out` in the state dir.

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
- Files: `SettingsWindowView.swift`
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

- Commits: the one that adds this entry (`git log -S ExtendKeepAwake --oneline`)
- Files: `internal/daemon/keepawake.go`, `handlers.go`, `internal/ipc/protocol.go`, `internal/cli/awake.go`, `awake_test.go`, `macos/Sources/GogumaUI/Model/Models.swift`, `IPC/DaemonClient.swift`, `Views/PopoverView.swift`, `Theme.swift`
- Restart the daemon after installing: an old daemon ignores `extend`, so `+30m` replaces the window instead. If launchd then refuses the new binary (`last exit reason = OS_REASON_CODESIGNING` in `launchctl print gui/$UID/glass.goguma.daemon`), `launchctl bootout` and `bootstrap` the agent plist again.
- Check: `go test ./internal/daemon/ -run TestExtendKeepAwake` and `go test ./internal/cli/ -run TestParseAwakeArg`. By hand: `goguma awake 1m`, then `goguma awake +2m`; `goguma status --json` shows `keep_awake_until` 3m from the first call. In the popover, "+" lists the same durations as Keep Awake, prefixed "+", and picking one moves the deadline by that much; the countdown ticks without the button or the digits moving.

## 14. Sleep when the last hold ends with the lid closed

macOS checks the lid only when it closes. A lid closed while goguma holds sleep off stays awake after the hold ends, until the battery runs flat. Now, when the last hold of any kind ends (Keep Awake, a job however it ended, `goguma run`, an agent, a cutout, Sleep Now, pause) with the lid closed, the daemon waits for the helper to confirm `disablesleep 0`, then runs `pmset sleepnow`. It never does while any hold is open. With an external display attached, or a display list it cannot read, it leaves the Mac awake. `sleep_after_wake` does not stop it (flip: add `|| !d.cfg.SleepAfterWake` to the hold check in `closedLidSleepDue`). Not covered: daemon shutdown or restart, the helper's dead-man release and its boot-time clear, since no daemon tick follows those. Linux is unchanged. README "A closed lid is different" says the same.

It also fixes the lid read itself. `wg_lid_closed` looked up `IOService:/IOResources/IOPMrootDomain`, which does not exist on Apple silicon (there it is `IOService:/AppleARMPE/IOPMrootDomain`), so the lid always read open. It now finds the root domain by class. That also turns on what already depended on the lid and never worked on these Macs: the lid-closed safety cutouts (`cutout.go`), "lid closed" in status, and the no-temperature warning (`warnings.go`). The thermal cutout can now fire: while holding with the lid closed at 80°C or more, it releases every hold, sends the cutout webhook, and refuses new holds until the Mac cools or the lid opens.

- Commits: the one that adds this entry (`git log -S maybeSleepClosedLid --oneline`)
- Files: `internal/daemon/sleepback.go`, `daemon.go`, `helperlink.go`, `lidsleep_test.go`, `keepawake_test.go`, `internal/power/power.go`, `platform_darwin.go`, `platform_linux.go`, `lid_darwin_test.go`, `README.md`
- Check: `go test ./internal/daemon/ -run 'Lid|ByPower|NeverSleeps|ConfirmTheBlock|WhilePaused|SleepAfterWakeOff|CancelsSleepBack|FailedSleep'` and, on a laptop, `go test ./internal/power/ -run TestLidReadsOnALaptop`. `goguma status` shows "lid closed" while the lid is closed. By hand, lid closed, nothing else holding: `goguma awake 1m`, close the lid, wait 3 min, open it. With no external display (battery or AC), `pmset -g log` shows a Sleep about a minute after closing and `daemon.log` says "holds ended with the lid closed; put the machine to sleep". With an external display it stays awake and logs "leaving the machine awake".

## 15. Menu bar updates at once for command-line holds

The menu bar learned about holds only by polling, every 30 seconds when no window is open. A hold opened by `goguma awake` or `goguma run` (anything but the menu's own Keep Awake) turned the icon `holdingInk` up to 30 seconds late, so a `goguma awake 1m` was orange for half its life or less. Now the daemon posts the Darwin notification `glass.goguma.holds` whenever a hold opens, closes, or a Keep Awake is extended or replaced (`announceHolds`, from `syncSleepBlock`), and the app refreshes on it (`observeHolds`). The poll stays as the fallback. A `goguma run` lease renewal does not post. The popover's line under the headline now ends "· +N more" for Keep Awake and `goguma run` too, not only for jobs, so a run started during Keep Awake shows in the menu. Linux is unchanged.

- Commits: the one that adds this entry (`git log -S announceHolds --oneline`)
- Files: `internal/daemon/daemon.go`, `announce_test.go`, `hold_test.go`, `keepawake_test.go`, `internal/power/power.go`, `platform_darwin.go`, `platform_linux.go`, `macos/Sources/GogumaUI/App/AppDelegate.swift`, `Views/PopoverView.swift`
- Restart the daemon and reopen the app after installing: each half does nothing without the other.
- Check: `go test ./internal/daemon/ -run 'Announce'`. By hand: `notifyutil -1 glass.goguma.holds` in one terminal, `goguma awake 1m` in another; it prints the name at once. With the menu bar app running, `goguma awake 1m` turns the icon orange within a second, and it goes back about a minute later. With Keep Awake on, `goguma run -- sleep 60` makes the menu read "Until <time> · +1 more".
