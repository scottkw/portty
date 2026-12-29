# Phase 30: Results

What was measured for the SFTP browser, one line per fact. Task 1 of 30-01 measured these in a real WKWebView, with a throwaway app in the guest `portty-test` on 2026-12-29. Later plans add their own lines.

## Facts to prove early (UI-SPEC)

- fact=keys result=PASS evidence=evidence/spike.log design=as in UI-SPEC section 3, no change of the Edit menu. Every key reaches the page as keydown before the menu sees it, and preventDefault keeps the menu from acting. In a text field and in the terminal ⌘A, ⌘C, ⌘V, ⌘X and ⌘Z keep their usual meaning.
- fact=terminal-drop result=PASS evidence=evidence/spike.log design=the option can be on (30-06). Today a Finder drop on a terminal does nothing at all, and with the option on and no listener it does the same nothing. The page may listen only while an SFTP tab is the visible one.
- fact=drop-place result=PASS evidence=evidence/spike.log design=folder rows can be drop targets (30-06). The coordinates equal the page's own at all four corners and at the first and last point of a 28px row, in a normal window and in full screen. No correction for the title bar.
- fact=pointer-drag result=PASS evidence=evidence/spike.log design=pointer events with pointer capture (30-06). No native drag starts, the events go on outside the window, Esc arrives. Text selection has to be prevented, see below.
- fact=rows result=PASS evidence=evidence/spike.log design=10,000 entries in one reply, about 60 rows drawn. First paint 55 to 66 ms and 306 ms in the very first run (bound 500), new sort 38 to 103 ms (bound 200), longest frame while scrolling 57 ms (bound 100). One frame of 244 ms in the very first run, while a screenshot of the guest was taken; it did not come back in five more runs, two of them in a freshly started app.
- fact=voiceover result=PASS evidence=evidence/spike.log design=role listbox with aria-activedescendant, aria-posinset and aria-setsize. VoiceOver says the row's name, "selected" and "(14 of 10,000)", also for the last row, which was not drawn before the jump.

## What this means for the panes and for later plans

- **Prevent only the keys a list knows** (30-01, 30-04, 30-06, 30-07). preventDefault on a key the menu owns, such as ⌘W or ⌘T, switches the menu item off while the list has the focus.
- **A list has to prevent Esc and Space** (30-01, 30-06). An Esc that isn't prevented takes the window out of full screen, also in the middle of a drag. A Space that isn't prevented scrolls the list by a page.
- **A drag has to prevent `selectstart` on the window while it runs** (30-06). `user-select: none` on the list alone isn't enough: once the pointer is over other text, that text gets selected.
- **A Finder drop on a text field** writes the path into the field, today and with the option on. While the page listens, the field gets nothing and the page gets the paths. So the path field of an SFTP tab stops taking drops unless 30-06 handles them.
- **While the page listens, a drop anywhere in the window arrives**, also one over a terminal or the sidebar. 30-06 has to check the place itself and must stop listening when no SFTP tab is visible.

## Unproven

- Home, End, Page Up and Page Down in the real web view: the screen helper couldn't send them. M-267 has them by hand.
- Speed on the real MacBook Airs; the guest is slower to start but runs on the same kind of chip.
