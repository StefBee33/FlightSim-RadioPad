# FlightSim RadioPad

**Version 0.17.8 (alpha) · Windows x64**

Never click and fly again! FlightSim RadioPad lets you control the flight simulator's COM and NAV radios, DME, transponder and barometric pressure with a standard numeric keypad. Its compact, movable, resizable Windows overlay can be made transparent. Fixed key assignments let you operate the controls by touch, without looking down at the keypad.

- Supports Microsoft Flight Simulator 2024 and X-Plane 12, with automatic simulator detection.
- Direct numeric frequency entry and activation, COM reception and microphone selection, DME HOLD, XPDR modes and IDENT, and barometric pressure and STD BARO control where supported.
- Current simulator data are the source of truth; RadioPad is designed to work alongside simulator-compatible pilot clients.
- Adjustable key timing, auto-repeat, overlay opacity, and import/export of personal preferences.

The standard Cessna 172 with G1000 avionics is the validated aircraft in both simulators. Other aircraft and avionics configurations are not yet covered by that validation. X-Plane 12 needs no additional plug-in. MSFS 2024 requires the official x64 SimConnect library, obtained separately; the optional original BARO bridge in this package enables full pressure control in the supported cockpit. MSFS 2020 and X-Plane 11 are not supported.

## Download and use

Download the corresponding Windows x64 ZIP from the repository's **Releases** section, extract it, read [RadioPadUserManual.md](RadioPadUserManual.md), and start `RadioPad.exe`. The separate [RadioPadRefCard.md](RadioPadRefCard.md) provides a compact keypad reference. No subscription or permanent background service is required. This is alpha software; feedback on simulator, version, aircraft, expected and actual behavior is welcome.

The Windows distribution includes the complete corresponding source. This repository's expanded source tree can also be built without proprietary SDK files. See [source/BUILD.md](source/BUILD.md) for precise Go build and regression-test instructions.

## License

Copyright 2026/2027 by StefBee33

FlightSim RadioPad is free and open-source software under the GNU General Public License, version 3 or (at your option) any later version. See [LICENSE](LICENSE), [LICENSE-NOTICE.md](LICENSE-NOTICE.md), [SIMCONNECT-EXCEPTION.txt](SIMCONNECT-EXCEPTION.txt) and [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md). Distributed without warranty. No Microsoft SDK or simulator binaries are included. For flight simulation only, not for actual aviation use.

Project credits and background are in the User Manual’s About section.
