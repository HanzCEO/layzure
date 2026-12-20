import { useEffect, type RefObject } from 'react'
import { api } from './api'

interface BrowserPlugin {
  activate?: (context: { root: HTMLElement, outlet: HTMLElement, api: typeof api, signal: AbortSignal }) => void | (() => void) | Promise<void | (() => void)>
}

export function useBrowserPlugins(active: boolean, root: RefObject<HTMLElement | null>, outlet: RefObject<HTMLElement | null>, address?: string) {
  useEffect(() => {
    if (!active || !root.current || !outlet.current) return
    const controller = new AbortController()
    const cleanups: (() => void)[] = []
    const context = { root: root.current, outlet: outlet.current, api: <T,>(path: string, body?: object) => api<T>(path, body, address), signal: controller.signal }

    async function load() {
      const entries = await api<string[]>('plugin-entrypoints')
      for (const entry of entries) {
        if (controller.signal.aborted) return
        try {
          const plugin: BrowserPlugin = await import(/* @vite-ignore */ entry)
          if (controller.signal.aborted) return
          const cleanup = await plugin.activate?.(context)
          if (cleanup) {
            if (controller.signal.aborted) cleanup()
            else cleanups.push(cleanup)
          }
        } catch (problem) {
          console.error('Could not activate Layzure plugin', entry, problem)
        }
      }
    }

    load().catch(problem => console.error('Could not load Layzure plugins', problem))
    return () => {
      controller.abort()
      for (const cleanup of cleanups.reverse()) {
        try { cleanup() } catch (problem) { console.error('Could not deactivate Layzure plugin', problem) }
      }
    }
  }, [active, root, outlet, address])
}
