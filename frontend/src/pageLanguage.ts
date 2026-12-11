import english from './en.json'

type Language = 'en' | 'ru'
function initial(): Language {
  try {
    const saved = new URLSearchParams(location.search).get('lang') || localStorage.getItem('tube:language')
    if (saved === 'en' || saved === 'ru') return saved
    return navigator.language?.startsWith('en') ? 'en' : 'ru'
  } catch { return 'ru' }
}
export let language = initial()
export function translate(key: keyof typeof english, lang = language) {
  return lang === 'en' ? english[key] : key
}

export function localizePage(onChange: (lang: Language) => void) {
  const size = document.documentElement.dataset.size || ''
  const nodes = [...document.querySelectorAll<HTMLElement>('[data-copy]')]
  const toggle = document.querySelector<HTMLButtonElement>('#language-switch')
  function apply(lang: Language) {
    language = lang
    document.documentElement.lang = lang
    try { localStorage.setItem('tube:language', lang) } catch { /* Storage is optional. */ }
    for (const el of nodes) {
      const key = el.dataset.copy as keyof typeof english
      const value = translate(key).replace('{size}', size)
      const attr = el.dataset.attr
      if (attr) el.setAttribute(attr, value)
      else if (el instanceof HTMLTitleElement) el.textContent = 'TubePreview | ' + value
      else el.textContent = value
    }
    if (toggle) {
      toggle.lang = lang === 'ru' ? 'en' : 'ru'
      toggle.querySelector('span')!.textContent = lang === 'ru' ? 'English' : 'Русский'
    }
    onChange(lang)
  }
  toggle?.addEventListener('click', () => apply(language === 'ru' ? 'en' : 'ru'))
  apply(language)
}
