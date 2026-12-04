import AppKit
import notify
import SwiftUI

/// Application shell.
///
/// Deliberately thin: it wires the store to the status item, installs a minimal
/// main menu, and gets out of the way. goguma's app does no privileged work
/// and holds no state of its own; everything lives in the daemon, and this is
/// a viewer with buttons.
@MainActor
final class AppDelegate: NSObject, NSApplicationDelegate {
    private var store: StatusStore { AppEnvironment.store }
    private var coordinator: WindowCoordinator { AppEnvironment.coordinator }

    /// Held for the process lifetime: releasing it removes the menu bar item.
    private var menuBar: FluidMenuBarExtraStatusItem?

    func applicationDidFinishLaunching(_: Notification) {
        // Menu bar app: no Dock icon, no app switcher entry, until a real
        // window opens (see WindowCoordinator).
        NSApp.setActivationPolicy(.accessory)
        NSApp.mainMenu = MainMenu.build()
        // The menu alone is not enough in a menu bar app; see EditingKeys.
        EditingKeys.install()

        installMenuBarItem()
        store.startPolling()
        observeWake()
        observeHolds()

        // Build the main window now, so the first click on Jobs or Settings
        // does not pay for it. See WindowCoordinator.prewarm.
        let warm = coordinator
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { warm.prewarm() }

        // One-off config read at launch. Settings is the only surface that
        // edits config, but the popover needs `low_battery_cutout_pct` to know
        // when to tint the battery reading as a problem, and waiting for the
        // user to open Settings first would leave that quietly wrong.
        Task { await store.loadConfig() }

        // Debug harness, reached only by an argument the app is never launched
        // with. See PasteSelfTest.
        if PasteSelfTest.runIfRequested(coordinator: coordinator) { return }

        presentFirstRunIfNeeded()
    }

    /// Opens the popover once, on the first launch that finds no daemon.
    ///
    /// This is an `LSUIElement` app: no Dock icon, no window, no app switcher
    /// entry. Double-clicking it in Applications therefore produced no visible
    /// response at all beyond a new glyph appearing among a row of menu bar
    /// icons. Someone who has just dragged an app across and opened it is
    /// entitled to think it failed, and the one thing they need to do next was
    /// behind a click they had no reason to make.
    ///
    /// Only when there is genuinely something to do. A launch that finds a
    /// working daemon opens nothing, because a menu bar app that presents
    /// itself unbidden every login is a worse offence than a quiet one.
    private func presentFirstRunIfNeeded() {
        guard Onboarding.canSelfInstall, !Onboarding.hasPresentedFirstRun else { return }

        // After the first poll, not immediately: the store starts in
        // `.connecting`, so asking now reports "not running" on every launch
        // including the ones where it is running perfectly well.
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { [weak self] in
            guard let self, self.store.connection.blocksContent else { return }
            Onboarding.hasPresentedFirstRun = true
            self.menuBar?.showWindow()
        }
    }

    /// Polls the moment the machine wakes, rather than whenever the timer next
    /// comes round.
    ///
    /// Idle polling is thirty seconds apart, so opening the lid showed whatever
    /// was true before it closed, for up to half a minute. Combined with the
    /// first socket attempt after a wake tending to fail, that is how a service
    /// which had been running throughout came to be reported as not running at
    /// all. The wake notification is the moment the answer changes, so it is
    /// the moment to ask.
    private func observeWake() {
        NSWorkspace.shared.notificationCenter.addObserver(
            forName: NSWorkspace.didWakeNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            guard let self else { return }
            Task { @MainActor in
                // A moment first: the socket, the daemon's own poll and the
                // network all come back over the second or so after a wake, and
                // asking into the middle of that is what produced the failure
                // being recovered from.
                try? await Task.sleep(for: .milliseconds(800))
                await self.store.refresh()
            }
        }
    }

    /// Refreshes when the daemon says its holds changed.
    ///
    /// A hold opened from the command line, `goguma awake` or `goguma run`,
    /// otherwise reached the menu bar only at the next idle poll, up to thirty
    /// seconds late. Mirrors `power.HoldsChanged`. The poll stays as the
    /// fallback for a daemon that does not post.
    private func observeHolds() {
        var token: Int32 = 0
        notify_register_dispatch("glass.goguma.holds", &token, .main) { [weak self] _ in
            MainActor.assumeIsolated {
                guard let self else { return }
                Task { await self.store.refresh() }
            }
        }
    }

    private func installMenuBarItem() {
        let window = FluidMenuBarExtraWindow(title: "goguma") {
            PopoverView(store: AppEnvironment.store, coordinator: AppEnvironment.coordinator)
        }
        menuBar = FluidMenuBarExtraStatusItem(
            title: "goguma",
            image: .direct(MenuBarIcon.image(for: store.state)),
            window: window,
            // Under the item and growing down-right, like every other menu.
            alignment: .left
        )
        trackIcon()
    }

    /// Keeps the menu bar glyph in step with the daemon.
    ///
    /// `withObservationTracking` fires once and then stops, so the callback
    /// re-arms it. Without the re-arm the icon updates exactly one time and
    /// then freezes on whatever state happened to be second, which looks
    /// identical to the daemon having stopped reporting.
    private func trackIcon() {
        withObservationTracking {
            menuBar?.button?.image = MenuBarIcon.image(for: store.state)
        } onChange: { [weak self] in
            Task { @MainActor in self?.trackIcon() }
        }
    }

    func applicationWillTerminate(_: Notification) {
        // Leave the daemon alone. Unlike some menu bar apps, quitting goguma
        // must NOT pause it: the daemon exists to wake the machine for cron jobs
        // whether or not anyone is looking at a UI, and silently disabling that
        // on quit would lose the user's jobs.
        store.stopPolling()
    }

    func applicationShouldTerminateAfterLastWindowClosed(_: NSApplication) -> Bool {
        false
    }

    /// Re-launching from Finder or Spotlight while already running. With no
    /// window open there is nothing to front, so show the Jobs window rather
    /// than appearing to do nothing.
    func applicationShouldHandleReopen(_: NSApplication, hasVisibleWindows: Bool) -> Bool {
        if hasVisibleWindows {
            NSApp.activate(ignoringOtherApps: true)
        } else {
            coordinator.showJobs()
        }
        return true
    }
}

/// The application main menu.
///
/// An accessory app has no menu bar until it becomes `.regular`, but the Edit
/// menu still has to exist before that happens: without it, ⌘X/⌘C/⌘V/⌘A do
/// nothing in the text fields of the job editor, which reads as a broken app.
enum MainMenu {
    static func build() -> NSMenu {
        let main = NSMenu()

        let appItem = NSMenuItem()
        let appMenu = NSMenu()
        appMenu.addItem(
            withTitle: "About goguma",
            action: #selector(NSApplication.orderFrontStandardAboutPanel(_:)),
            keyEquivalent: ""
        )
        appMenu.addItem(.separator())
        appMenu.addItem(
            withTitle: "Hide goguma",
            action: #selector(NSApplication.hide(_:)),
            keyEquivalent: "h"
        )
        appMenu.addItem(.separator())
        appMenu.addItem(
            withTitle: "Quit goguma",
            action: #selector(NSApplication.terminate(_:)),
            keyEquivalent: "q"
        )
        appItem.submenu = appMenu
        main.addItem(appItem)

        // The Edit menu, and why it has to exist at all.
        //
        // ⌘V is not handled by the text field. AppKit turns the keystroke into
        // a menu key-equivalent lookup first, and only if some menu item claims
        // `paste:` is the message sent down the responder chain to the field
        // editor. An app with no Edit menu therefore has text fields that
        // cannot be pasted into — the stock failure of an `LSUIElement` app,
        // which starts with no menu bar and gets one only if it builds it.
        //
        // Titled explicitly. `NSMenuItem()` begins with an empty title, which
        // leaves the menu installed but with nothing to click on in the menu
        // bar: no way to see that Cut, Copy and Paste are there, or what their
        // shortcuts are. (The app menu above gets away with an empty title
        // because AppKit names the first item after the application itself.
        // Nothing does that for the ones after it.)
        //
        // Selectors as bare strings, in a table. `#selector(NSText.paste(_:))`
        // produces exactly `paste:` and would work identically; the table is
        // for the reader, because what matters about these is that they are the
        // standard editing messages in the standard order, and a list says that
        // better than six near-identical calls. `#selector` does carry one real
        // hazard here — `NSText.copy(_:)` can resolve against `NSObject.copy()`
        // — but that is a reason to be careful, not the reason for the shape.
        //
        // `target` stays nil so each item dispatches down the responder chain
        // to whatever has focus. That is the whole mechanism: the menu item
        // claims the key equivalent, the field editor performs it.
        let editItem = NSMenuItem()
        editItem.title = "Edit"
        let editMenu = NSMenu(title: "Edit")
        for (title, selector, key) in [
            ("Undo", "undo:", "z"),
            ("Redo", "redo:", "Z"),
        ] {
            editMenu.addItem(withTitle: title, action: Selector(selector), keyEquivalent: key)
        }
        editMenu.addItem(.separator())
        for (title, selector, key) in [
            ("Cut", "cut:", "x"),
            ("Copy", "copy:", "c"),
            ("Paste", "paste:", "v"),
            ("Delete", "delete:", ""),
            ("Select All", "selectAll:", "a"),
        ] {
            editMenu.addItem(withTitle: title, action: Selector(selector), keyEquivalent: key)
        }
        editItem.submenu = editMenu
        main.addItem(editItem)

        let windowItem = NSMenuItem()
        windowItem.title = "Window"
        let windowMenu = NSMenu(title: "Window")
        windowMenu.addItem(
            withTitle: "Close", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w"
        )
        windowMenu.addItem(
            withTitle: "Minimize", action: #selector(NSWindow.performMiniaturize(_:)),
            keyEquivalent: "m"
        )
        windowItem.submenu = windowMenu
        main.addItem(windowItem)

        return main
    }
}
