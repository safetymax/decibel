import { mount } from 'svelte'
import '@fontsource-variable/fraunces/full.css'
import '@fontsource-variable/fraunces/full-italic.css'
import '@fontsource-variable/atkinson-hyperlegible-next'
import '@fontsource-variable/jetbrains-mono'
// Name style fonts (Self Expression Update): bundled, never fetched. Latin only to keep the app small.
import '@fontsource-variable/fredoka/index.css'
import '@fontsource-variable/caveat/index.css'
import '@fontsource/silkscreen/latin-400.css'
import '@fontsource/bebas-neue/latin-400.css'
import './lib/tokens.css'
import './lib/theme.css'
import App from './App.svelte'

// The desktop app's voice overlay window loads the same page with ?overlay=1 and shows only that.
// Loaded on demand, so its styles never reach the main window.
const target = document.getElementById('app')!
if (new URLSearchParams(location.search).has('overlay')) import('./ui/Overlay.svelte').then((m) => mount(m.default, { target }))
else mount(App, { target })
import('./lib/desktop/selftest').then((m) => m.maybeSelfTest())
