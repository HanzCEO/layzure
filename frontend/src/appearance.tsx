import { createContext, useContext, useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { DesktopIcon, MoonIcon, SunIcon, TrashIcon, UploadSimpleIcon } from '@phosphor-icons/react'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle, DialogTrigger } from '@/components/ui/dialog'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Label } from '@/components/ui/label'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { applyAppearance, loadAppearance, maxThemes, parseTheme, saveAppearance, systemDarkMode } from '@/lib/appearance'
import type { AppearanceSettings, ColorMode } from '@/lib/appearance'

const modes = [
  { id: 'light', label: 'Light', Icon: SunIcon },
  { id: 'dark', label: 'Dark', Icon: MoonIcon },
  { id: 'system', label: 'System', Icon: DesktopIcon },
] as const

const AppearanceContext = createContext<{
  settings: AppearanceSettings
  update: (settings: AppearanceSettings) => void
} | null>(null)

export function AppearanceProvider({ children }: { children: ReactNode }) {
  const [settings, setSettings] = useState(loadAppearance)

  useEffect(() => {
    function updateSystemMode() { applyAppearance(settings) }
    updateSystemMode()
    systemDarkMode.addEventListener('change', updateSystemMode)
    return () => systemDarkMode.removeEventListener('change', updateSystemMode)
  }, [settings])

  function update(next: AppearanceSettings) {
    saveAppearance(next)
    applyAppearance(next)
    setSettings(next)
  }

  return <AppearanceContext value={{ settings, update }}>{children}</AppearanceContext>
}

function useAppearance() {
  const context = useContext(AppearanceContext)
  if (!context) throw new Error('Appearance settings are unavailable.')
  return context
}

export function AppearanceControls() {
  const { settings, update } = useAppearance()
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const input = useRef<HTMLInputElement>(null)
  const controlID = useId()
  const selected = settings.plugins.find(plugin => plugin.id === settings.theme)

  function change(next: AppearanceSettings) {
    update(next)
    setError('')
    setNotice('')
  }

  async function importTheme(file?: File) {
    if (!file) return
    setError('')
    setNotice('')
    try {
      if (file.size > 32_768) throw new Error('Choose a theme file smaller than 32 KB.')
      let json: unknown
      try {
        json = JSON.parse(await file.text())
      } catch {
        throw new Error('Choose a valid JSON theme file.')
      }
      const theme = parseTheme(json)
      const plugins = settings.plugins.filter(plugin => plugin.id !== theme.id)
      if (plugins.length >= maxThemes) throw new Error('Remove an installed theme before adding another.')
      change({ ...settings, theme: theme.id, plugins: [...plugins, theme] })
      setNotice(`Applied ${theme.name}.`)
    } catch (problem) {
      setError((problem as Error).message)
    }
  }

  function setMode(mode: ColorMode) { change({ ...settings, mode }) }

  return (
    <div className="appearance-controls">
      <fieldset className="appearance-field">
        <legend>Color mode</legend>
        <div className="mode-options">
          {modes.map(({ id, label, Icon: ModeIcon }) => (
            <Label key={id} className="mode-option">
              <input type="radio" name={controlID + "-mode"} value={id} checked={settings.mode === id} onChange={() => setMode(id)} />
              <ModeIcon aria-hidden size={19} /> {label}
            </Label>
          ))}
        </div>
      </fieldset>
      <div className="appearance-field">
        <Label htmlFor={controlID + "-theme"}>Theme</Label>
        <NativeSelect className="w-full" id={controlID + "-theme"} value={settings.theme} onChange={event => change({ ...settings, theme: event.target.value })}>
          <NativeSelectOption value="">Layzure default</NativeSelectOption>
          {settings.plugins.map(plugin => <NativeSelectOption value={plugin.id} key={plugin.id}>{plugin.name}</NativeSelectOption>)}
        </NativeSelect>
      </div>
      <div className="appearance-actions">
        <input ref={input} type="file" aria-label="Theme JSON file" accept=".json,application/json" hidden onChange={event => {
          const file = event.target.files?.[0]
          event.target.value = ''
          void importTheme(file)
        }} />
        <Button type="button" variant="outline" onClick={() => input.current?.click()}><UploadSimpleIcon /> Import theme</Button>
        {selected && <Button type="button" variant="ghost" onClick={() => {
          change({ ...settings, theme: '', plugins: settings.plugins.filter(plugin => plugin.id !== selected.id) })
          setNotice(`Removed ${selected.name}.`)
        }}><TrashIcon /> Remove theme</Button>}
      </div>
      <a className="theme-example" href="/themes/moss.json" download>Download an example theme</a>
      {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
      {notice && <p role="status" className="muted">{notice}</p>}
    </div>
  )
}

export function Appearance() {
  const { settings } = useAppearance()
  const Icon = modes.find(mode => mode.id === settings.mode)?.Icon ?? DesktopIcon
  return (
    <Dialog>
      <DialogTrigger render={<Button type="button" variant="outline" size="icon" aria-label="Appearance" title="Appearance" />}>
        <Icon aria-hidden />
      </DialogTrigger>
      <DialogContent className="appearance-dialog">
        <DialogHeader>
          <DialogTitle>Appearance</DialogTitle>
          <DialogDescription>Set the color mode and theme for this browser.</DialogDescription>
        </DialogHeader>
        <AppearanceControls />
      </DialogContent>
    </Dialog>
  )
}
