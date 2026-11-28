// Files that run code when opened (programs, scripts, installers, shortcuts, documents with macros).
// Decibel never opens downloads itself; these get a warning in the message and a question before saving.

const PROGRAM = new Set([
  // Windows programs, installers, scripts, shortcuts
  'exe', 'msi', 'msix', 'msixbundle', 'appx', 'appxbundle', 'com', 'scr', 'pif', 'cpl', 'dll', 'sys', 'bat', 'cmd', 'ps1', 'psm1', 'psd1',
  'vbs', 'vbe', 'js', 'jse', 'wsf', 'wsh', 'hta', 'lnk', 'url', 'reg', 'msc', 'gadget', 'application', 'appref-ms', 'inf', 'scf', 'chm',
  // disk images that Windows mounts and runs from with one click
  'iso', 'img', 'vhd', 'vhdx',
  // Linux, macOS, cross-platform
  'appimage', 'sh', 'bash', 'zsh', 'run', 'bin', 'deb', 'rpm', 'flatpakref', 'snap', 'desktop', 'command', 'app', 'dmg', 'pkg', 'jar', 'py', 'pyw', 'pl', 'apk',
  // office files with macros
  'docm', 'dotm', 'xlsm', 'xltm', 'xlam', 'pptm', 'potm', 'ppam', 'ppsm', 'sldm',
])

/** Bidi controls can make 'gpj.exe' look like 'exe.jpg' (right-to-left override): shown and saved without them. */
const BIDI = /[‎‏‪-‮⁦-⁩]/g
export function plainFileName(name: string): string {
  return name.replace(BIDI, '')
}

/** The file's real last extension, lower case ('' when none). Trailing dots/spaces are ignored like Windows does. */
export function fileExt(name: string): string {
  const n = plainFileName(name).replace(/[. ]+$/, '')
  const i = n.lastIndexOf('.')
  return i > 0 ? n.slice(i + 1).toLowerCase() : ''
}

/** True when opening the file could run code on the computer. */
export function isProgramFile(name: string): boolean {
  return PROGRAM.has(fileExt(name))
}
