# Building the Decibel desktop app on Windows

One-time setup (PowerShell):

```powershell
winget install --id Rustlang.Rustup -e
rustup default stable-msvc
winget install --id Microsoft.VisualStudio.2022.BuildTools -e --override "--quiet --add Microsoft.VisualStudio.Workload.VCTools --includeRecommended"
winget install --id OpenJS.NodeJS.LTS -e
npm install -g pnpm
winget install --id Git.Git -e
```

(WebView2 is already part of Windows 10/11.)

Build:

```powershell
git clone <path-or-url-of-the-decibel-repo> decibel
cd decibel
pnpm install
cd desktop
..\client\node_modules\.bin\tauri build
```

The installer lands in `desktop\src-tauri\target\release\bundle\nsis\Decibel_0.1.0_x64-setup.exe`.
Installing it registers `decibel://` links, so clicking an invite opens the app.

## Voice (libwebrtc) on Windows (2026-11-24)
- libwebrtc is built with the static C runtime (/MT). The Rust side must match: `desktop/src-tauri/.cargo/config.toml` sets `+crt-static` for the MSVC target, and `tauri.conf.json` sets `build.windows.staticVCRuntime = false` (otherwise tauri-build links the UCRT dynamically and the link fails with undefined `strlen`, `round`, ...).
- Don't set `CARGO_TARGET_X86_64_PC_WINDOWS_MSVC_RUSTFLAGS` in the environment: it replaces cargo-xwin's own linker flags.
- Cross-building needs clang 21 (clang-cl shim) for libwebrtc's headers.
