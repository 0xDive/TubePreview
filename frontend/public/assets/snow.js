const toggle = document.querySelector('#snow-toggle')
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)')
const snow = document.createElement('div')
snow.className = 'snow'
snow.setAttribute('aria-hidden', 'true')

function fillSky() {
  const count = Math.min(96, Math.max(24, Math.round(innerWidth / 16)))
  const flakes = document.createDocumentFragment()
  for (let i = 0; i < count; i++) {
    const flake = document.createElement('span')
    const depth = Math.random()
    const size = i % 4 === 0 ? 10 + depth * 10 : 1.5 + depth * 2.5
    const duration = innerHeight / (24 + depth * 36)
    flake.style.left = `${100 * (i + Math.random()) / count}%`
    flake.style.width = `${size}px`
    flake.style.opacity = String(0.28 + depth * 0.46)
    flake.style.setProperty('--fall-time', `${duration}s`)
    flake.style.setProperty('--offset', `${-Math.random() * duration}s`)
    flake.style.setProperty('--drift', `${Math.random() * 80 - 40}px`)
    flakes.append(flake)
  }
  snow.replaceChildren(flakes)
}

let enabled = true
function sync() {
  toggle.hidden = reducedMotion.matches
  toggle.setAttribute('aria-pressed', String(enabled))
  if (!enabled || reducedMotion.matches) {
    snow.remove()
  } else if (!snow.isConnected) {
    fillSky()
    document.body.prepend(snow)
  }
}

function restore() {
  try { enabled = localStorage.getItem('tube:snow') !== 'off' } catch { /* Storage is optional. */ }
  sync()
}

toggle.addEventListener('click', () => {
  enabled = !enabled
  try { localStorage.setItem('tube:snow', enabled ? 'on' : 'off') } catch { /* Keep the page preference. */ }
  sync()
})
reducedMotion.addEventListener('change', sync)
window.addEventListener('pageshow', event => {
  if (event.persisted) restore()
})
matchMedia('(max-width: 680px)').addEventListener('change', () => {
  if (snow.isConnected) fillSky()
})
restore()
