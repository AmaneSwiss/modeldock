'use strict'

// Apply the saved preference before the stylesheet paints the first frame.
;(() => {
  const key = 'modeldock.appearance'
  const root = document.documentElement
  const media = matchMedia('(prefers-color-scheme: dark)')
  const defaults = {mode: 'system', accent: 'green'}
  let form

  function apply({mode, accent}) {
    root.dataset.mode = mode
    root.dataset.color = accent
    if (!form) return
    form.elements.mode.value = mode
    form.elements.accent.value = accent
    document.getElementById('modeHint').textContent = mode === 'system'
      ? t('systemHint') + ' · ' + t(media.matches ? 'dark' : 'light')
      : t('saved')
  }

  function restore() {
    let saved
    try { saved = JSON.parse(localStorage.getItem(key)) } catch {}
    apply({
      mode: ['light', 'dark'].includes(saved?.mode) ? saved.mode : defaults.mode,
      accent: ['green', 'blue', 'purple', 'cyan', 'orange', 'pink'].includes(saved?.accent)
        ? saved.accent : defaults.accent
    })
  }

  restore()
  document.addEventListener('DOMContentLoaded', () => {
    const dialog = document.getElementById('appearance')
    form = dialog.querySelector('form')
    apply({mode: root.dataset.mode, accent: root.dataset.color})
    for (const trigger of document.querySelectorAll('[data-appearance]')) {
      trigger.addEventListener('click', () => dialog.showModal())
    }
    form.addEventListener('change', () => {
      const selection = Object.fromEntries(new FormData(form))
      apply(selection)
      try { localStorage.setItem(key, JSON.stringify(selection)) } catch {}
    })
    document.getElementById('resetTheme').addEventListener('click', () => {
      apply(defaults)
      try { localStorage.removeItem(key) } catch {}
    })
    document.addEventListener('localechange', () => apply({mode:root.dataset.mode, accent:root.dataset.color}))
    media.addEventListener('change', () => {
      if (root.dataset.mode === 'system') apply({mode: 'system', accent: root.dataset.color})
    })
    window.addEventListener('storage', e => {
      if (e.key === key || e.key === null) restore()
    })
  })
})()
