# Building FlightSim RadioPad 0.17.8 (alpha)

Copyright 2026/2027 by StefBee33. GPL-3.0-or-later; see the root `LICENSE`, `LICENSE-NOTICE.md`, and `SIMCONNECT-EXCEPTION.txt`.

## Requirements

Go 1.24.4 (the exact toolchain used for the distributed executable), from <https://go.dev/dl/>. RadioPad uses the Go standard library; there are no external Go modules, C compilers, SDK headers or build-time simulator libraries required. The optional MSFS BARO bridge is supplied as original JavaScript, XML and package metadata and does not require compiling. Tests use the simulator mock harness; neither simulator nor an SDK is required to build the executable.

For MSFS use at runtime only, obtain the official Microsoft Flight Simulator 2024 SDK/64-bit SimConnect.dll separately under its own applicable terms. No SDK files are distributed. See the User Manual, section 2.3.

## Native Windows x64 build (PowerShell)

Open PowerShell in this `source` directory:

```powershell
$env:GO111MODULE='off'
$env:CGO_ENABLED='0'
$env:GOOS='windows'
$env:GOARCH='amd64'
go version
go test ./...
go build -trimpath -ldflags="-s -w -H=windowsgui" -o ../RadioPad.exe .
```

The executable is written into the parent directory. Start it normally; `--help` and `--version` are supported informational options. See the User Manual for configuration and installation. The compiler's executable timestamps and toolchain/environment details may vary; byte-identical hashes across systems are not promised.

## Cross-build from Linux (or a POSIX-compatible shell)

Open a terminal in this `source` directory:

```sh
export GO111MODULE=off CGO_ENABLED=0
go version
go test ./...
GOOS=windows GOARCH=amd64 go test -c -o /tmp/radiopad-windows.test.exe .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o ../RadioPad.exe .
```

Cross-compiled tests cannot execute on Linux without a compatible runtime. Run the native Windows test and live cockpit checks on a Windows machine before claiming verification on that platform.

## Tray icon artwork

The editable pixel-art source for the distributed tray icon is `tools/make-tray-icon.py`. Install Pillow (`python -m pip install Pillow`) in a development environment, then from `source/` run `python tools/make-tray-icon.py regenerated.ico`. The script only writes a new output file. If intentionally changing the artwork, update both `source/tray.ico` (embedded by Go) and `RadioPad-Tray.ico` in the parent folder from that output. The original ICO files are already supplied, so Pillow is not needed to build RadioPad.

## Development and regression tests

The ordinary Windows executable accepts only `--help` and `--version` as informational requests and uses the tray Settings dialog for configuration. A separate development executable can be built with `go build -tags radiopaddev -o RadioPad-dev.exe .`; never distribute it as the normal application. The developer flag parser is excluded from the ordinary Windows target.

The Linux development browser harness uses Python 3, Playwright and a local Chromium executable. Install Playwright in a Python virtual environment with `python -m pip install playwright` and install a compatible Chromium, providing its executable path in `CHROMIUM`. The test harness uses its own mock simulator on localhost (port 8086); do not run it alongside another service on that port. From `source/`:

```sh
export GO111MODULE=off CGO_ENABLED=0
go build -tags radiopaddev -o /tmp/radiopad-dev .
export CHROMIUM=/path/to/chromium
XDG_CONFIG_HOME=$(mktemp -d) python3 check.py /tmp/radiopad-dev
COM833_TEST=1 XDG_CONFIG_HOME=$(mktemp -d) python3 check.py /tmp/radiopad-dev
BARO_TEST=1 XDG_CONFIG_HOME=$(mktemp -d) python3 check.py /tmp/radiopad-dev
DME_TEST=1 XDG_CONFIG_HOME=$(mktemp -d) python3 check.py /tmp/radiopad-dev
XDG_CONFIG_HOME=$(mktemp -d) python3 check-native-view.py /tmp/radiopad-dev
cd ..
node source/check-msfs-pfd.cjs
```

The optional BARO bridge's runtime files must keep their exact bytes in Git checkouts: its layout metadata records file sizes. If modifying the bridge intentionally, regenerate `layout.json` to reflect the files shipped and update its package version as appropriate. Do not copy any stock simulator or SDK code into a release.
