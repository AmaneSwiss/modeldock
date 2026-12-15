'use strict'

const i18n = (() => {
  const key = 'modeldock.language'
  const root = document.documentElement
  const has = id => Object.hasOwn(translations, id)

  function match(languages) {
    for (const tag of languages) {
      try {
        const locale = new Intl.Locale(tag)
        if (has(locale.baseName)) return [locale.baseName,locale.baseName]
        if (locale.language === 'zh') return [locale.maximize().script === 'Hant' ? 'zh-Hant' : 'zh-Hans',locale.baseName]
        if (['no','nn'].includes(locale.language)) return ['nb',locale.baseName]
        if (has(locale.language)) return [locale.language,locale.baseName]
      } catch { /* Ignore invalid locale tags and try the next preference. */ }
    }
    return ['en','en']
  }

  const resolve = tags => match(tags)[0]
  let formatLocale
  function preference() {
    try { return localStorage.getItem(key) || 'auto' } catch { return 'auto' }
  }
  function apply(id) {
    const automatic = !has(id)
    const [language,format] = automatic
      ? match([...(navigator.languages || []), navigator.language, Intl.DateTimeFormat().resolvedOptions().locale].filter(Boolean))
      : [id,id]
    formatLocale = format
    root.lang = language
    root.dir = ['ar','he','fa'].includes(language) ? 'rtl' : 'ltr'
    root.dataset.language = automatic ? 'auto' : language
  }
  function t(id, values = {}) {
    const message = translations[root.lang]?.[id] || translations.en[id] || id
    return message.replace(/\{(\w+)\}/g, (_, field) => '\u2068' + values[field] + '\u2069')
  }
  function render() {
    document.title = 'ModelDock · ' + t('catalog')
    for (const node of document.querySelectorAll('[data-i18n]')) node.textContent = t(node.dataset.i18n)
    for (const node of document.querySelectorAll('[data-label]')) node.setAttribute('aria-label',t(node.dataset.label))
    for (const node of document.querySelectorAll('[data-placeholder]')) node.placeholder = t(node.dataset.placeholder)
    for (const node of document.querySelectorAll('[data-appearance]')) node.title = t('appearance')
    for (const select of document.querySelectorAll('.language select')) {
      select.options[0].textContent = t('automatic') + ' · ' + t('name')
      select.value = root.dataset.language
      select.title = t('language') + ' · ' + t('name')
      select.setAttribute('aria-label',select.title)
      select.previousElementSibling.textContent = root.lang.startsWith('zh') ? t('name').slice(0,2) : root.lang.toUpperCase()
    }
  }

  function change(id) {
    apply(id)
    render()
    document.dispatchEvent(new Event('localechange'))
  }
  apply(preference())
  document.addEventListener('DOMContentLoaded', () => {
    for (const select of document.querySelectorAll('.language select')) {
      select.add(new Option('', 'auto'))
      for (const [id, data] of Object.entries(translations)) {
        const option = new Option(data.name, id)
        option.lang = id
        option.dir = 'auto'
        select.add(option)
      }
      select.addEventListener('change', () => {
        const id = select.value
        try {
          if (id === 'auto') localStorage.removeItem(key)
          else localStorage.setItem(key,id)
        } catch { /* The current page can still switch languages. */ }
        change(id)
      })
    }
    render()
    window.addEventListener('languagechange', () => {
      if (root.dataset.language === 'auto') change('auto')
    })
    window.addEventListener('storage', event => {
      if (event.key === key || event.key === null) change(preference())
    })
  })
  return {t,resolve,get locale(){return formatLocale}}
})()
const t = i18n.t
