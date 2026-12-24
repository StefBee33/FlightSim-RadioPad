# FlightSim RadioPad — User Manual

**Version 0.17.8 (alpha) · Windows x64**

## Why FlightSim RadioPad?

Have you ever found it difficult to tune your COM and NAV radios, enter your transponder code or set the barometric pressure in your flight simulator by using a mouse to fiddle with tiny knobs with two concentric rings and a central push-button? All while flying? Did it feel like threading a needle while driving your car? The motto "never text and drive" exists for a reason! If so, FlightSim RadioPad might be for you! Never click and fly again!

FlightSim RadioPad lets you operate your flight simulator's radios, transponder and barometric pressure setting with a numeric keypad, without repeatedly reaching for the mouse. A compact, always-on-top overlay shows the current instrument settings and the values you enter.

You can use the numeric keypad on a full-size keyboard or a separate USB or Bluetooth numeric keypad that sends standard Windows keypad events. (The USB keypad has been tested; Bluetooth models have not yet been individually verified.) The keys have fixed functions so that you can learn to operate them by touch, without looking at the keypad.

If you are choosing a separate numeric keypad, preferably select a model with a **Backspace** key. Not all numeric keypads have one; without it, you may need to reach for the main keyboard to correct an entry, type the value anew, or use / or * to discard the entry and move to another instrument.

## FlightSim RadioPad at a glance

**Compatibility and requirements**

- 64-bit Windows, Microsoft Flight Simulator 2024 or X-Plane 12.
- Standard numeric keypad, built-in or external. No specialised hardware required.
- Standalone application. X-Plane requires no additional plug-in; MSFS requires the official x64 SimConnect library, with an optional bridge for full BARO functionality in the supported cockpit.

**Key features**

- **Operate by touch, with tactile feedback:** tune COM and NAV radios, operate DME, set the transponder code, trigger IDENT and adjust barometric pressure with the numeric keypad, where supported by the aircraft and simulator.
- **One source of truth:** the simulator is authoritative. RadioPad displays actual simulator readback rather than assuming a requested instrument change succeeded or maintaining a simulated instrument state of its own.
- **Automatic simulator detection:** one application for both supported simulators.
- **Pilot client interoperability:** designed to work transparently with simulator-connected pilot clients such as swift, Altitude (IVAO), vPilot and xPilot (VATSIM), without a separate RadioPad integration. Synchronization of radio reception, microphone selection and IDENT has been verified with Altitude in MSFS 2024 and X-Plane 12 (see section 5.4).
- **Flexible overlay:** always on top, draggable, resizable and designed not to be click-through. Adjustable opacity with immediate preview (see section 4.2).
- **Uninterrupted flying:** the overlay does not take keyboard focus away from the simulator.
- **Simple keypad control:** Num Lock switches between RadioPad and normal Windows keypad operation. A compact Pause/Resume button provides an alternative while Num Lock remains on.
- **Protection against unintended changes:** input validation, deliberate long presses for selected functions and confirmation of simulator changes.
- **Personal preferences:** adjustable keypress timings, auto-repeat speed, startup pressure unit and opacity. Persistent settings with JSON import/export.

For flight simulation only.

## Contents

1. [System requirements](#1-system-requirements)
2. [Installation and first launch](#2-installation-and-first-launch)
3. [Keypad capture](#3-keypad-capture)
4. [The overlay](#4-the-overlay)
5. [Operating the instruments](#5-operating-the-instruments)
6. [Settings](#6-settings)
7. [Importing and exporting settings](#7-importing-and-exporting-settings)
8. [Resetting and recovering](#8-resetting-and-recovering)
9. [Optional simulator launchers](#9-optional-simulator-launchers)
10. [About](#10-about)

## 1. System requirements

- 64-bit Windows.
- Microsoft Flight Simulator 2024 (MSFS 2024) or X-Plane 12.
- A numeric keypad, integrated into your keyboard or connected separately.

The standard Cessna 172 with G1000 avionics is the validated aircraft in both simulators. The program has been tested on the ground and in flight in both simulators, and interoperability with Altitude (IVAO) has also been verified. Other aircraft and avionics configurations are not yet covered by that validation. Pilot client interoperability with Altitude (IVAO) is described in section 5.4. MSFS 2020 and X-Plane 11 are not supported.

X-Plane uses its local Web API v3 (normally port 8086) and does not require an additional plug-in. MSFS 2024 requires the official 64-bit SimConnect library from its SDK. An optional bridge enables BARO control in the supported MSFS aircraft.

Administrator privileges are not required. The RadioPad overlay is a separate Windows window.

### 1.1 A practical, inexpensive keypad setup

A separate numeric keypad can be positioned within easy reach, so that you can operate the radios by touch without taking your other hand off the flight controls. Choose one with a Backspace key, preferably conveniently located in the upper-right corner. A dedicated `00` key is also useful, although two presses of `0` work just as well.

To prevent a lightweight keypad from sliding around on your desk, attach adhesive-backed smartphone suction pads to its underside. These are normally intended to stick to the back of a phone. Silicone suction pads are a good choice, as they resist ageing. If dust reduces their grip, wipe the cups with a damp cloth and allow them to dry before reattaching the keypad.

1. Clean the underside of the keypad and the desk surface.
2. If the original rubber feet protrude and prevent the suction cups from contacting the desk, carefully remove those feet first if necessary.
3. Attach the suction pads with their adhesive sides facing the keypad and the suction cups facing the desk. Press the keypad onto a clean, smooth surface.

For example, the LogiLink ID0184 v2 USB numeric keypad has Backspace in the upper-right corner and a `00` key. In December 2026 it cost €8.49 from Amazon. A pair of LAB31 smartphone suction pads cost €0.87 at Action in the Netherlands, bringing the total to just €9.36. These are examples of actual purchase prices; prices and availability may vary.

## 2. Installation and first launch

### 2.1 Install FlightSim RadioPad

1. Extract the downloaded ZIP archive into a folder of your choice.
2. Double-click `RadioPad.exe`. No command window, browser or web server is opened.
3. Start your simulator, load the supported aircraft, and power its avionics.
4. Switch **Num Lock on** to display the overlay.
5. When the simulator is ready, if capture is paused, click the round **Resume** button (▶) at the top right of the overlay. Alternatively, click the RadioPad icon in the Windows notification area (system tray) and select **Resume keypad capture**.

If just one supported simulator is detected, it is selected automatically. If both are detected, choose the one you want in the overlay. Only one simulator is controlled at a time.

By default, the program starts in read-only mode. It begins controlling the selected simulator only when keypad capture is enabled and current instrument data have been verified.

Only one instance of FlightSim RadioPad can run at a time.

### 2.2 Show the tray icon in Windows 11

The notification icon gives you access to capture control, settings, layout recovery and Quit. Windows may initially hide it behind the caret next to the clock.

To keep the icon visible:

1. Right-click an empty area of the taskbar and select **Taskbar settings**.
2. Expand **Other system tray icons** (show or hide additional system tray icons).
3. Find RadioPad and switch its toggle on.

Alternatively, on Windows configurations that support dragging notification icons, open the caret menu and drag the icon to the visible notification area **to the right of the caret**, not to the main taskbar on its left. Windows may treat an executable in a different folder as a new tray application.

### 2.3 Microsoft Flight Simulator 2024

Install the official MSFS 2024 SDK if the SimConnect library is not already available. The Microsoft SDK and SimConnect.dll are not supplied with RadioPad; obtain them separately under their own license terms. FlightSim RadioPad normally locates it at:

```text
C:\MSFS 2024 SDK\SimConnect SDK\lib\SimConnect.dll
```

If the SDK is installed elsewhere, the optional Windows environment variable `MSFS2024_SDK` must point to the SDK's root directory. Use the official x64 library on a local fixed drive.

If RadioPad displays **Cannot load SimConnect.dll. See manual, section 2.3.**, it was unable to load the required SimConnect library. Check that the official x64 SDK library is present at the path above, or set `MSFS2024_SDK` to the actual SDK root directory. Restart RadioPad after correcting the SDK installation or changing the environment variable. Until the library can be loaded and cockpit data verified, MSFS keypad capture remains inactive. X-Plane does not require SimConnect.

#### Optional BARO bridge

To locate the Community folder, start MSFS and open **Marketplace → My Library → Settings** (the gear beside the search bar). Select **Open** to open the Community folder in File Explorer. This also works if you have moved the Community folder. See the [official instructions](https://flightsimulator.zendesk.com/hc/en-us/articles/17046732768796-3rd-party-add-ons-and-Community-folder).

The bridge permits numeric pressure adjustments and true STD BARO operation in the supported MSFS G1000 cockpit.

1. Close MSFS completely.
2. Copy the supplied `radiopad-msfs2024-baro-bridge` folder into your simulator's Community folder.
3. Restart MSFS.

Without the bridge, BARO is read-only: both pressure units remain visible, and you can exchange their display positions. COM, NAV and XPDR operation does not require the bridge.

To uninstall the bridge, close MSFS, remove that bridge folder from Community and restart the simulator when desired. It does not replace stock aircraft files.

## 3. Keypad capture

### 3.1 Num Lock

| Num Lock | Behavior |
| --- | --- |
| **On** | Overlay visible. FlightSim RadioPad captures the numeric keypad if capture is enabled and the simulator is ready. |
| **Off** | Overlay hidden. Windows and other applications receive the keypad normally. |

You can temporarily return the keypad to Windows simply by switching Num Lock off. Switch it on again to continue using FlightSim RadioPad, provided capture is still enabled and the cockpit is ready.

Num Lock handover preserves an unfinished numerical entry while its original instrument data and simulator session remain valid. This is the same freeze/thaw behavior as deliberate Pause/Resume (section 3.2).

The main keyboard's digits, operators, Return and Escape remain available to other applications. Both Backspace keys are captured while keypad capture is active, because Windows does not distinguish them for this purpose.

### 3.2 Pause, resume and automatic capture

The round button at the top right of the overlay and the tray menu are equivalent ways of deliberately pausing or resuming keypad capture.

| Button | Tray command | Effect |
| --- | --- | --- |
| Pause (two vertical bars, ⏸) | **Pause keypad capture** | Frees the keypad while Num Lock remains on, so you can use it for numerical entry in Windows. The overlay remains visible and read-only. |
| Resume (right-pointing triangle, ▶) | **Resume keypad capture** | Requests keypad capture again. Capture becomes active when cockpit data are verified and Num Lock is on. |

The symbol shows the action the button performs, not whether simulator data are currently available. Move the pointer over the button to see the tooltip **Pause keypad capture** or **Resume keypad capture**. The green simulator dot indicates live data (see section 4.1). While deliberately paused with live cockpit data, instrument values continue to be updated but are dimmed. The selection highlight and any pending entry are hidden until capture resumes. A normal pause is indicated by the footer **Read-only. Keypad capture paused. Click Resume or use tray.**

An intentional Pause remains in effect even if you cycle Num Lock. When you pause and resume with the button or tray menu, or temporarily turn Num Lock off and back on, an unfinished numerical entry is retained as long as its original instrument data and simulator session remain valid. If that basis is no longer valid, the entry is discarded. An unfinished long press of the minus key (−) and any auto-repeat are cancelled when capture stops; no previous keypress is replayed.

**Start keypad capture automatically** is an optional, persistent tray setting. Enable it if you want the keypad to be captured on subsequent launches as soon as the simulator and cockpit are ready. This setting takes effect the next time RadioPad starts.

### 3.3 Interruptions and recovery

If current simulator data become temporarily unavailable, FlightSim RadioPad suspends capture and clears unfinished entries and gestures. If capture was enabled before the interruption, it resumes automatically when the same supported cockpit and simulator process are verified again and Num Lock is on. No previous keypress is replayed.

An unconfirmed change is different. The program cannot always determine whether the simulator performed the requested action, so it suspends capture and asks you to acknowledge the situation deliberately.

1. Check the actual setting in the simulator cockpit.
2. Make sure manual capture is resumed, using the round Resume button or tray menu if deliberately paused.
3. After the warning appears and manual capture has been resumed, press Num Lock yourself to turn it **off, then on**. If Num Lock was already off, turn it on to see the message and then perform a complete off/on cycle.
4. Wait for **Keypad capture resumed**. Re-enter the change only if it is still needed.

No unconfirmed command is sent again automatically. Neither the Resume button nor the Resume command in the tray replaces the required cockpit check and Num Lock off/on cycle. Capture resumes only when current cockpit data are verified. If the keypad hook itself stops working, quit and restart FlightSim RadioPad.

## 4. The overlay

The overlay is a movable Windows window that stays above the simulator without taking Windows focus. Keypad capture works independently of which window has focus.

### 4.1 Reading the display

| Row | Active (left) | Standby (right) | Status below the label |
| --- | --- | --- | --- |
| COM | Active communication frequency | Standby frequency | RX and MIC |
| NAV | Active navigation frequency | Standby frequency | |
| DME | Station identifier and distance, when available | Receiver frequency | NAV source or HOLD |
| XPDR | Transponder code | Transponder mode | IDENT, while active |
| BARO | Equivalent pressure in the other unit | Pressure in the selected entry unit | STD, when engaged |

The highlighted row is the instrument selected for keypad operation. The footer describes the current state, entry errors and the outcome of requested changes.

A green dot beside the simulator name indicates a live connection, not necessarily active keypad capture. Dimmed instrument values indicate suspended or read-only operation. The round Pause/Resume button at the top right reflects the manual capture setting (see section 3.2); the footer reports whether capture is actually active. An amber dot during a long press indicates that the threshold has been reached; release the key to request the action. It is not confirmation from the simulator.

### 4.2 Position, size and opacity

- Drag the title to move the overlay.
- Drag an edge or corner to resize it.
- Double-click the title to alternate between the minimum size and the last larger size.
- Adjust opacity in **Settings** to see more or less of the simulator behind the overlay.

Position and dimensions are remembered between sessions.

**MSFS 2024 limitation:** If the overlay is positioned over interactive cockpit instruments, moving the pointer across a nearby knob or switch towards the overlay title can occasionally leave the simulator's cockpit tooltip active. Dragging the overlay at that moment may also change the underlying cockpit control. Prefer placing the overlay away from clickable instruments, and approach the title from an area without interactive controls when moving it. If this occurs, release the mouse button and check the affected cockpit setting before continuing.

### 4.3 Switching simulators

Click the simulator name to open the selector. A greyed-out simulator is not available for selection. Click the current button again to close the selector without changing your selection.

Changing simulator clears the previous session and any unfinished entry. Capture resumes only if it was enabled and the newly selected cockpit is verified. If a simulator closes, choose a detected simulator when ready.

## 5. Operating the instruments

A compact printable overview is available in [RadioPadRefCard.md](RadioPadRefCard.md).

### 5.1 General keypad operation

| Key | Function |
| --- | --- |
| `/` | Previous row; discard pending entry. |
| `*` | Next row; discard pending entry. |
| `0`–`9` / `00` | Enter digits / two zeros. |
| Enter | Confirm and set the entered value. |
| Backspace | Delete a digit; keep pressed for Windows auto-repeat. Both Backspace keys are captured while capture is active. |
| Decimal point / comma | No action; consumed while capture is active. |

Keep `/` or `*` pressed to auto-repeat (default 4 rows/sec, 250 ms start delay). When the cursor reaches the top or bottom, it wraps around to the bottom or top again.

Digits are entered without a decimal point. Invalid entries are not sent to the simulator. The footer explains the error; use the keypad functions in the table to correct or discard an invalid entry.

### 5.2 COM and NAV

Select the appropriate COM or NAV row and enter the desired **standby** frequency. For example, enter `122815` for 122.815 MHz on COM, or `10840` for 108.40 MHz on NAV.

- **Enter** sets the standby frequency.
- **Plus (+)** swaps active and standby frequencies. If a valid entry is pending, it sets the standby frequency first and then swaps after confirmation.
- **Minus (−), COM only:** tap to toggle receive (RX). Keep minus pressed until the amber dot appears, then release to select the microphone (MIC) for transmission on that COM radio. The previously selected MIC radio remains on receive.

FlightSim RadioPad supports 25 kHz and 8.33 kHz spacing for COM channels. For 8.33 kHz in MSFS, set COM channel spacing in the cockpit to 8.33 kHz. NAV frequencies are spaced in 50 kHz intervals.

To change COM spacing in the MSFS 2024 C172 G1000 NXi:

1. On the MFD, turn the outer FMS knob to the AUX page group.
2. Turn the inner FMS knob to select **System Setup 1**.
3. Press the inner FMS knob to activate the cursor. Use the outer knob to select **COM Configuration → Channel Spacing**.
4. Use the inner knob to choose 8.33 kHz and press ENT to confirm. Press the FMS knob to exit cursor mode. In this cockpit, the single channel spacing setting applies to both COM radios.

In X-Plane no such extra setup is needed in the supported C172.

The default MIC selection threshold is 300 ms. FlightSim RadioPad does not operate push-to-talk.

### 5.3 DME

The DME row shows the receiver frequency and the currently received station and distance, if available. The status below the label identifies NAV1, NAV2 or HOLD.

In the supported X-Plane cockpit:

- **Plus (+)** changes the paired NAV source when HOLD is not engaged.
- **Tap minus (−)** to engage HOLD, retaining the current receiver frequency independently of subsequent NAV frequency changes. If HOLD is already engaged, a tap does nothing.
- **Long-press minus (−)** until the amber dot appears, then release to toggle HOLD on or off.

When disengaging HOLD, the last known NAV source is restored. If the program connects while HOLD is already engaged and the previous NAV source is unknown, disengage HOLD in the cockpit.

The default HOLD toggle threshold is 900 ms. If the receiver is still retuning, DME may temporarily show no distance and decline a new command.

In the supported MSFS cockpit, DME is read-only. The program displays available NAV-paired reports and does not infer a HOLD mode.

### 5.4 XPDR (transponder)

Select the XPDR row and enter a code using digits 0–7. The code appears in the left column.

- **Enter** sets the code. Short entries are padded on the right with zeros (for example, `04` becomes `0400`).
- **Plus (+)** with no entry pending cycles the supported transponder modes. Only Enter commits a pending code.

The validated modes are STBY, ON and ALT in MSFS; X-Plane also supports GND. Other reported modes may be displayed, such as TA ONLY (Traffic Advisory only) and TA/RA (Traffic Advisory and Resolution Advisory), but are not keypad-selectable.

**Long-press minus (−)** until the amber dot appears, then release to trigger IDENT. The default threshold is 600 ms. Use IDENT only on ATC request. The program displays **IDENT** beneath XPDR while the simulator confirms that IDENT is active; the code and mode remain visible. The simulator clears IDENT automatically. A short press does nothing. IDENT requires verified readback and XPDR ON or ALT; it is not sent again while already active or while an unfinished code is being entered.

Three-way synchronization of radio reception, microphone selection and IDENT has been verified with Altitude (IVAO) in MSFS 2024 and, with one exception, in X-Plane 12. In X-Plane 12, triggering IDENT in RadioPad or in the cockpit is reflected in all three applications. Triggering IDENT in Altitude itself does not change the simulator’s IDENT state and therefore does not appear in RadioPad. RadioPad always displays the IDENT state reported by the simulator.

### 5.5 BARO (barometric pressure)

BARO displays the same pressure in hPa and inHg. The unit on the right is the unit in which you enter the pressure.

| Action | Key or entry |
| --- | --- |
| Enter 1024 hPa | `1024`, Enter (hPa on the right) |
| Enter 29.92 inHg | `2992`, Enter (inHg on the right) |
| Exchange units | Plus with no entry pending |
| Set pressure and exchange units | Plus with a valid entry pending |

Short entries are padded on the right with zeros: `101` in hPa gives 1010 hPa; `299` in inHg gives 29.90 inHg. A decimal point is not required.

The accepted input range is 850–1100 hPa or its equivalent in inHg; only the pressure setting of the pilot-side altimeter can be changed.

Exchanging units without an entry changes the display and entry unit only. It does not change the simulator's pressure or the saved unit startup preference. Plus after a rejected entry discards the entry and exchanges units without writing.

#### Standard pressure (STD BARO)

Long-press **minus (−)** until the amber dot appears, then release to engage or disengage STD BARO. The default threshold is 600 ms. A short press does nothing.

When genuine standard mode is confirmed, **STD** appears beneath BARO, with both pressure values still displayed. A numerical setting of 1013 hPa does not by itself imply standard mode. Disengaging STD restores the pressure saved by the simulator. Disengage STD before entering a numerical pressure.

In the supported MSFS cockpit, STD BARO requires the main PFD page (where “PFD Opt” is assigned to the fourth softkey). If a submenu is open, use BACK in the cockpit and then try again.

## 6. Settings

Open **Settings…** from the tray menu.

| Group | Setting | Factory default | Allowed values |
| --- | --- | ---: | --- |
| Keypad | MIC selection delay | 300 ms | 100–2000 ms |
| Keypad | DME HOLD toggle delay | 900 ms | 100–2000 ms |
| Keypad | XPDR IDENT trigger delay | 600 ms | 100–2000 ms |
| Keypad | STD BARO toggle delay | 600 ms | 100–2000 ms |
| Keypad | Up/down auto-repeat | 4 rows/sec | 0–20 (0 = off) |
| Keypad | Auto-repeat start delay | 250 ms | 0–2000 ms |
| BARO | Start with pressure unit | hPa | hPa or inHg |
| Overlay | Opacity | 100% | 10–100% |

Delays specify how long minus must remain pressed before the long-press action is available on release. The shorter MIC threshold facilitates radio handovers; the longer DME, IDENT and STD thresholds make these actions more deliberate.

Auto-repeat applies to `/` and `*`: the first movement is immediate, then repeat begins after the longer of the configured start delay and one repeat interval. For example, 4 rows per second with a 250 ms delay gives evenly spaced movements. Releasing the key or interrupting capture stops the repeat. Backspace uses normal Windows keyboard auto-repeat when editing an entry, independently of these settings.

The startup pressure unit is the unit used for numerical entry when FlightSim RadioPad starts. If you change the saved startup unit in Settings, the overlay immediately uses the new entry unit, without writing pressure to the simulator. If you leave the saved choice unchanged, an existing temporary unit exchange is preserved.

The opacity slider previews the overlay immediately, even when Num Lock is off. At 100% the overlay is fully opaque. Lower values reveal instruments or other displays behind it.

- **OK** saves and applies the settings.
- **Cancel**, or closing the dialog, leaves the previous settings unchanged and restores the original opacity.
- **Restore factory defaults** fills the dialog with its factory values; select OK to save them.

Capture is temporarily suspended while the tray menu is open. Opening Settings, About or an import/export dialog also suspends capture and clears unfinished entries.

## 7. Importing and exporting settings

Your personal settings are saved automatically and restored on the next launch. You do not need to import a file at every startup.

To save a portable set of preferences:

1. Choose **Export settings…** in the tray.
2. Select a location and filename for the JSON file.

To restore a set of preferences:

1. Choose **Import settings…** in the tray.
2. Select the corresponding JSON file.
3. Review the proposed values and confirm.

The import applies the saved startup pressure unit, delays, auto-repeat and opacity after confirmation. Invalid or incompatible files are rejected. You can keep multiple named exports, for example for different personal pressure-unit and keypad-delay preferences.

Exports do not include the automatic keypad capture setting, overlay position or dimensions, simulator instrument values or aircraft profiles.

### 7.1 Storage locations

| File | Windows location |
| --- | --- |
| Personal settings | `%APPDATA%\RadioPad\settings-v5.json` |
| Automatic capture preference | `%APPDATA%\RadioPad\auto-capture-v1.txt` |
| Overlay position and dimensions | `%LOCALAPPDATA%\RadioPad\overlay-v1.json` |

Paste either directory path into File Explorer's address bar to locate the files if they have been created.

Personal settings are stored in the user's roaming application-data directory. Window placement and size are stored locally because they depend on the computer's monitor arrangement. These settings are independent of the executable's installation folder. Use the tray and Settings to manage them rather than editing the files manually.

## 8. Resetting and recovering

| Problem | What to do |
| --- | --- |
| Overlay not visible | Turn Num Lock on; if necessary, use the tray layout commands below. |
| Overlay is outside the visible screen | Open the tray on the desired monitor and choose **Bring RadioPad Overlay to this screen**. The window retains its size. |
| Restore the original overlay layout | Choose **Reset RadioPad Overlay layout** in the tray. This restores the default layout and both saved sizes. |
| Keypad goes to Windows | Check Num Lock, capture status and current simulator data. If deliberately paused, use the Resume button or tray command. |
| Change not confirmed | Check the cockpit; Resume if deliberately paused; cycle Num Lock off/on as described in [Keypad capture](#3-keypad-capture). |
| Cannot load SimConnect.dll | Check the official x64 MSFS SDK installation and path (section 2.3). |
| MSFS BARO is read-only | Check the optional bridge installation. For STD BARO, also check that the main PFD page is displayed. |
| DME source and frequency disagree | Wait for the receiver to finish retuning. Check the cockpit if the disagreement persists. |
| Simulator is not available | Ensure the simulator is running, the supported aircraft is loaded, and the required interface is available. |
| Keypad hook has stopped | Quit and restart FlightSim RadioPad. |

FlightSim RadioPad does not automatically move an overlay after a monitor is disconnected. The tray layout commands also work while Num Lock is off.

### Quit and uninstall

Choose **Quit** in the tray to close the overlay and return the keypad to Windows. Instrument settings are not automatically reverted when you quit.

To remove the application, quit it and remove its installation folder. If you also want to remove your saved preferences, remove the RadioPad-specific files listed in section 7.1. The optional MSFS BARO bridge can be removed separately (see section 2.3).

## 9. Optional simulator launchers

FlightSim RadioPad can be started manually or together with your simulator using a small Windows command file. No permanent background service is necessary.

The following examples use illustrative installation paths; replace them with your own paths. Save the desired example as a `.cmd` file. You can create a shortcut to it and set **Properties → Run → Minimized** if you do not want the command window to appear briefly when launched.

### X-Plane 12

```bat
@echo off
start "" /D "C:\X-Plane 12" "C:\X-Plane 12\X-Plane.exe"
start "" /D "C:\FlightSim RadioPad" "C:\FlightSim RadioPad\RadioPad.exe"
```

### MSFS 2024 (Microsoft Store / Xbox installation)

```bat
@echo off
start "" explorer.exe "shell:AppsFolder\Microsoft.Limitless_8wekyb3d8bbwe!App"
start "" /D "C:\FlightSim RadioPad" "C:\FlightSim RadioPad\RadioPad.exe"
```

The MSFS launch command above is for the Microsoft Store/Xbox app installation, including a locally installed PC Game Pass copy. MSFS 2024 is also available on Steam; for a Steam installation, use Steam’s launch command for the simulator. The simulator can take some time to load; FlightSim RadioPad waits for supported cockpit data. If you already have FlightSim RadioPad running, there is no need to start it again.

## 10. About

Copyright 2026/2027 by StefBee33

Project credits:

Design & Research: Albert  
Development & Research: Djinni  
Design & Testing: StefBee33

Behind the names:

Albert is named after Albert Einstein, the AI personal assistant in Frederik Pohl's Heechee saga (Gateway). He is also a bit like C-3PO (from Star Wars, by George Lucas).

Djinni is named after the Djinn of Aladdin's magic lamp from Alf Layla wa Layla (One Thousand and One Nights). He is also a bit like R2-D2 (from Star Wars, by George Lucas).

Both are AI assistants who contributed to the creation of RadioPad.

Both are also a bit like Robbi, from "Robbi, Tobbi und das Fliewatüüt", by Boy Lornsen (https://en.wikipedia.org/wiki/Robbi,_Tobbi_und_das_Fliewat%C3%BC%C3%BCt).

This is The Age of the Art, inspired by the D'ni Art of Writing in Myst and its sequels, the series of computer games originated by Rand and Robyn Miller.

As you can see, this work has many spiritual fathers.

### License

FlightSim RadioPad is free and open-source software, licensed under the GNU General Public License, version 3 or (at your option) any later version (GPL-3.0-or-later), with a limited additional permission for dynamic linking to the separately obtained Microsoft SimConnect library and for the optional BARO bridge’s use of simulator-provided interfaces. It is supplied without warranty, for flight simulation only.

The complete corresponding source code is included in the Windows distribution and also available separately. See `LICENSE`, `LICENSE-NOTICE.md`, `SIMCONNECT-EXCEPTION.txt` and `THIRD-PARTY-NOTICES.md` in the distribution for details.
