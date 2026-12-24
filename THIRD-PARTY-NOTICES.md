# Third-party notices

The Windows x64 executable in this distribution was built with Go 1.24.4 using the standard library, with CGO disabled and no external Go modules. The Go runtime, standard library and vendored packages retain their upstream licenses. Exact notices supplied with the compiler and relevant dependencies are reproduced under `third-party/go1.24.4/`.

- Go: `LICENSE`, `PATENTS`.
- Standard-library vendored packages: `src/vendor/golang.org/x/{crypto,net,sys,text}/LICENSE` and `PATENTS`.
- Additional notices embedded in the Go runtime and math/cryptography source: `embedded-notices.txt` and `src/crypto/internal/fips140/nistec/fiat/README`.
- The compiler's `src/crypto/internal/boring/LICENSE` is also reproduced for completeness; this Windows build does not use GOEXPERIMENT=boringcrypto or the Linux BoringSSL object.

The Go distribution is available from <https://go.dev/dl/>; its source and licensing information are available from <https://go.dev/src/> and <https://go.dev/LICENSE>.

All these files are provided under their respective upstream terms, not under FlightSim RadioPad's GPL. The Go toolchain itself is not included.

Microsoft SimConnect.dll and the Microsoft Flight Simulator SDK are not distributed. Use the official SDK obtained separately, under its applicable licensing terms. The optional RadioPad BARO bridge is original project code, not a copy of stock simulator code. No X-Plane software is included. See [LICENSE-NOTICE.md](LICENSE-NOTICE.md) and [SIMCONNECT-EXCEPTION.txt](SIMCONNECT-EXCEPTION.txt).
