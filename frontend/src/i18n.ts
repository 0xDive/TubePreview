import { ref } from 'vue'
import type { Group } from './gallery'
import { language, translate } from './pageLanguage'

export const locale = ref(language)
export function t(key: Parameters<typeof translate>[0]) {
  return translate(key, locale.value)
}

const names: Partial<Record<typeof language, Intl.DisplayNames>> = {}
export function languageName(code: string) {
  try {
    const lang = locale.value
    const formatter = names[lang] ??= new Intl.DisplayNames(lang, { type: 'language' })
    return formatter.of(code) || code
  } catch { return code }
}

export function coverCaption(group: Group) {
  const labels = group.labels
  const main = labels.some(label => label.kind === 'default') ? t('Основная обложка') : ''
  const locales = new Set(labels.flatMap(label => label.locale ? [label.locale] : []))
  const language = locales.size === 1 ? languageName([...locales][0]) : ''
  const variants = new Set(labels.flatMap(label => label.variant ? [label.variant] : []))
  if (variants.size) {
    const names = [...variants].sort((a, b) => a - b).map(n => t('Вариант') + ' ' + n)
    return [main, language, ...names].filter(Boolean).join(', ')
  }
  if (main) return main
  if (language) return language
  if (locales.size > 1) return t('Языковая версия')
  return labels.some(label => label.kind === 'generated_frame') ? t('Кадр из видео') : t('Основная обложка')
}
