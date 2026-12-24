# FlightSim RadioPad — Reference Card

**Version 0.17.8 (alpha) · Numeric keypad**

## General

| Key | Function |
| --- | --- |
| `/` | Previous row; discard pending entry. |
| `*` | Next row; discard pending entry. |
| `0`–`9` / `00` | Enter digits / two zeros. |
| Enter | Confirm and set the entered value. |
| Backspace | Delete a digit; keep pressed for Windows auto-repeat. Both Backspace keys are captured while capture is active. |
| Decimal point / comma | No action; consumed while capture is active. |

Keep `/` or `*` pressed to auto-repeat (default 4 rows/sec, 250 ms start delay). When the cursor reaches the top or bottom, it wraps around to the bottom or top again.

## Instrument controls

| Instrument | Enter | Plus (+) | Tap minus (−) | Long-press minus (−) |
| --- | --- | --- | --- | --- |
| COM | Set standby | Swap¹ | Toggle RX | Select MIC (300 ms) |
| NAV | Set standby | Swap¹ | — | — |
| DME² | — | Change NAV source³ | Engage HOLD | Toggle HOLD (900 ms) |
| XPDR | Set code | Cycle mode⁴ | — | Trigger IDENT⁶ (600 ms) |
| BARO⁵ | Set pressure | Exchange units¹ | — | Toggle STD (600 ms) |

1. If a valid value is pending, set it first, then swap or exchange after confirmation. For BARO, plus after a rejected entry discards the entry and exchanges units without writing.
2. DME control is available in the supported X-Plane cockpit; in the supported MSFS cockpit, DME is read-only.
3. Only when HOLD is off. A tap of minus when already in HOLD leaves HOLD on.
4. Only when no code is pending. Enter alone commits a transponder code (digits 0–7). Short codes are padded with zeros on the right (for example, `04` becomes `0400`).
5. Numeric BARO and STD control require the optional Community bridge in MSFS. Disengage STD before entering numeric pressure.

6. IDENT is available in XPDR ON or ALT when readback is verified, no code is pending and IDENT is not already active. Use only on ATC request; the simulator ends IDENT automatically.

**Long presses:** keep minus pressed until the amber dot appears, then release. The dot indicates the release threshold, not simulator confirmation. All timings shown are adjustable factory defaults.

**Entry examples:** COM `122815` → 122.815 MHz; NAV `10840` → 108.40 MHz; XPDR `0421` → 0421; BARO `1024` → 1024 hPa or `2992` → 29.92 inHg, according to the right-hand entry unit. Short BARO entries are padded with zeros on the right: `101` → 1010 hPa; `299` → 29.90 inHg. No decimal point is required.

## Capture and overlay

| Control / situation | Action |
| --- | --- |
| Num Lock on | Show overlay; capture when enabled and cockpit data are current. |
| Num Lock off | Hide overlay; return keypad to Windows. |
| Temporary data loss | If capture was enabled, wait for automatic recovery. No old command is replayed. |
| Change not confirmed | Check cockpit; Resume if deliberately paused; then press Num Lock yourself to turn it off/on and wait for verified data. |
| Pause (⏸) or tray Pause | Deliberately pause capture; overlay stays visible and read-only with Num Lock on. |
| Resume (▶) or tray Resume | Request capture; Num Lock cannot override deliberate Pause. |
| Unfinished numerical entry | Preserved across normal Pause/Resume and Num Lock off/on while the original instrument data and session remain valid. Hidden while paused. Long presses and auto-repeat are cancelled. |
| Move / resize overlay | Drag title / edge or corner. In MSFS, avoid placing the overlay over clickable cockpit controls. |
| Compact / larger overlay | Double-click title. |
| Lost overlay (off-screen) | Tray → Bring RadioPad Overlay to this screen. |
| Reset layout | Tray → Reset RadioPad Overlay layout. |
| Settings | Tray → Settings… |

A green dot beside the simulator name indicates a live connection, not necessarily active keypad capture. The round Pause/Resume button shows the manual capture setting; the footer reports the action’s outcome.

For flight simulation only.

For installation, settings and detailed procedures, see [RadioPadUserManual.md](RadioPadUserManual.md).
