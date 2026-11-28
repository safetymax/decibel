// libwebrtc's desktop capture on Linux (xdg-desktop-portal / PipeWire) calls into GLib and GIO.
// The Tauri app links them through GTK anyway; tests and examples need them spelled out.
fn main() {
    if std::env::var("CARGO_CFG_TARGET_OS").as_deref() == Ok("linux") {
        for l in ["gio-2.0", "gobject-2.0", "glib-2.0"] {
            println!("cargo:rustc-link-lib=dylib={l}");
        }
    }
}
