// Appearance scheme ('light' | 'dark'), persisted under crm:scheme and applied
// to <html data-weft-scheme="..."> before first paint and when toggled.
import { onMounted, ref } from 'vue'
import { usePrePaint } from '@weft/ui'

export type ColorScheme = 'light' | 'dark'

export const SCHEME_STORAGE_KEY = 'crm:scheme'

export const SCHEME_PREPAINT = `try{var s=localStorage.getItem(${JSON.stringify(SCHEME_STORAGE_KEY)});if(s==="light"||s==="dark")document.documentElement.setAttribute("data-weft-scheme",s)}catch(e){}`

const currentScheme = ref<ColorScheme>('light')
let initialized = false

function detectInitialScheme(): ColorScheme {
  if (typeof window === 'undefined') return 'light'
  try {
    const saved = window.localStorage.getItem(SCHEME_STORAGE_KEY)
    if (saved === 'light' || saved === 'dark') return saved
  } catch {
    // Ignore storage access errors.
  }
  const attr = document.documentElement.getAttribute('data-weft-scheme')
  if (attr === 'light' || attr === 'dark') return attr
  if (typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: dark)').matches) {
    return 'dark'
  }
  return 'light'
}

export function applyScheme(next: ColorScheme): void {
  currentScheme.value = next
  if (typeof document !== 'undefined') {
    document.documentElement.setAttribute('data-weft-scheme', next)
  }
  if (typeof window !== 'undefined') {
    try {
      window.localStorage.setItem(SCHEME_STORAGE_KEY, next)
    } catch {
      // Ignore storage access errors.
    }
  }
}

export function useAppearance() {
  usePrePaint('crm:scheme', SCHEME_PREPAINT)
  onMounted(() => {
    if (!initialized) {
      initialized = true
      const detected = detectInitialScheme()
      currentScheme.value = detected
      document.documentElement.setAttribute('data-weft-scheme', detected)
    }
  })
  return {
    scheme: currentScheme,
    setScheme: applyScheme,
  }
}
