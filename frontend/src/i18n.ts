import { ref, watch } from 'vue'
import english from './en.json'
import type { Group } from './gallery'

type Language = 'en' | 'ru'
function initial(): Language {
  try {
    const saved = new URLSearchParams(location.search).get('lang') || localStorage.getItem('tube:language')
    if (saved === 'en' || saved === 'ru') return saved
    return navigator.language?.startsWith('en') ? 'en' : 'ru'
  } catch { return 'ru' }
}
export const locale = ref<Language>(initial())
export function switchLocale() { locale.value = locale.value === 'ru' ? 'en' : 'ru' }
export function t(key: keyof typeof english) { return locale.value === 'en' ? english[key] : key }
export function languageName(code: string) {
  try { return new Intl.DisplayNames(locale.value, { type: 'language' }).of(code) || code } catch { return code }
}
export function coverCaption(group: Group) {
  const labels = group.labels
  if (labels.some(label => label.kind === 'default')) return t('Основная обложка')
  const locales = new Set(labels.flatMap(label => label.locale ? [label.locale] : []))
  const language = locales.size === 1 ? languageName([...locales][0]) : ''
  const variant = labels.find(label => label.variant)?.variant
  if (variant) return [language, t('Вариант') + ' ' + variant].filter(Boolean).join(', ')
  if (language) return language
  if (locales.size > 1) return t('Языковая версия')
  return labels.some(label => label.kind === 'generated_frame') ? t('Кадр из видео') : t('Основная обложка')
}
export function localizePage() {
  const size = document.documentElement.dataset.size || ''
  const nodes = [...document.querySelectorAll<HTMLElement>('[data-copy]')]
  watch(locale, lang => {
    document.documentElement.lang = lang
    try { localStorage.setItem('tube:language', lang) } catch { /* Storage is optional. */ }
    for (const el of nodes) {
      const key = el.dataset.copy as keyof typeof english
      const value = (key === 'Размер и варианты' && lang === 'ru' ? 'Основная обложка, языковые версии и другие варианты, которые удастся найти. Обычно обложки доступны в размере __PREVIEW_SIZE__. Для номерных вариантов используем крупнейшую найденную копию.' : t(key)).replace('__PREVIEW_SIZE__', size)
      const attr = el.dataset.attr
      if (attr) el.setAttribute(attr, value)
      else if (el instanceof HTMLTitleElement) el.textContent = 'TubePreview | ' + value
      else el.textContent = value
    }
    const toggle = document.querySelector('#language-switch')
    if (toggle) toggle.textContent = lang === 'ru' ? 'English' : 'Русский'
  }, { immediate: true })
}
