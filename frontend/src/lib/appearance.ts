const colors = [
  'background', 'foreground', 'card', 'card-foreground', 'popover', 'popover-foreground',
  'primary', 'primary-foreground', 'secondary', 'secondary-foreground', 'muted', 'muted-foreground',
  'accent', 'accent-foreground', 'destructive', 'border', 'input', 'ring',
] as const

type Color = typeof colors[number]
type Palette = Partial<Record<Color, string>>
export type ColorMode = 'system' | 'light' | 'dark'

export interface ThemePlugin {
  version: 1
  id: string
  name: string
  light: Palette
  dark: Palette
  radius?: number
}

export interface AppearanceSettings {
  mode: ColorMode
  theme: string
  plugins: ThemePlugin[]
}

const storageKey = 'layzure.appearance.v1'
const defaultSettings: AppearanceSettings = { mode: 'system', theme: '', plugins: [] }
export const systemDarkMode = window.matchMedia('(prefers-color-scheme: dark)')
export const maxThemes = 24

function record(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
}

function readPalette(value: unknown, mode: string): Palette {
  if (!record(value)) throw new Error(`Add a ${mode} palette to the theme file.`)
  const palette: Palette = {}
  for (const [token, color] of Object.entries(value)) {
    if (!colors.includes(token as Color)) throw new Error(`Unknown theme color “${token}”.`)
    if (typeof color !== 'string' || !/^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/i.test(color)) {
      throw new Error(`Use a hex color for “${token}”, such as #282828.`)
    }
    palette[token as Color] = color
  }
  return palette
}

export function parseTheme(value: unknown): ThemePlugin {
  if (!record(value) || value.version !== 1 || typeof value.id !== 'string' || !/^[a-z0-9][a-z0-9-]{0,63}$/.test(value.id) ||
      typeof value.name !== 'string' || !value.name.trim() || value.name.length > 64) {
    throw new Error('A theme needs version 1, a lowercase ID, and a short name.')
  }
  const { radius } = value
  if (radius !== undefined && (typeof radius !== 'number' || !Number.isInteger(radius) || radius < 0 || radius > 24)) {
    throw new Error('Use a corner radius between 0 and 24 pixels.')
  }
  return {
    version: 1,
    id: value.id,
    name: value.name.trim(),
    light: readPalette(value.light, 'light'),
    dark: readPalette(value.dark, 'dark'),
    radius,
  }
}

export function loadAppearance(): AppearanceSettings {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(storageKey) ?? 'null')
    if (!record(saved)) return defaultSettings
    const plugins: ThemePlugin[] = []
    if (Array.isArray(saved.plugins)) {
      for (const value of saved.plugins.slice(0, maxThemes)) {
        try {
          const theme = parseTheme(value)
          if (!plugins.some(plugin => plugin.id === theme.id)) plugins.push(theme)
        } catch {
          // A theme may no longer match the supported format.
        }
      }
    }
    return {
      mode: saved.mode === 'light' || saved.mode === 'dark' ? saved.mode : 'system',
      theme: plugins.find(plugin => plugin.id === saved.theme)?.id ?? '',
      plugins,
    }
  } catch {
    return defaultSettings
  }
}

export function saveAppearance(settings: AppearanceSettings) {
  try {
    localStorage.setItem(storageKey, JSON.stringify(settings))
  } catch {
    // The current page can still use the selected appearance without storage.
  }
}

export function applyAppearance(settings: AppearanceSettings) {
  const dark = settings.mode === 'dark' || (settings.mode === 'system' && systemDarkMode.matches)
  const root = document.documentElement
  root.classList.toggle('dark', dark)
  const plugin = settings.plugins.find(item => item.id === settings.theme)
  const palette = dark ? plugin?.dark : plugin?.light
  for (const color of colors) {
    const value = palette?.[color]
    if (value) root.style.setProperty('--' + color, value)
    else root.style.removeProperty('--' + color)
  }
  if (plugin?.radius !== undefined) root.style.setProperty('--radius', `${plugin.radius}px`)
  else root.style.removeProperty('--radius')
}
