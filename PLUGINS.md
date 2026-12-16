# Developing plugins for Layzure

Use JavaScript ES modules for both the browser and server. TypeScript is also a good choice when the project benefits from types. Compile or bundle it to `.mjs` before distributing the package.

Open **Plugins** in the private Layzure dashboard to install a ZIP or enter a public GitHub repository URL such as `https://github.com/owner/repository`. GitHub installs use the default branch. Automatic updates are off initially. **Update now** checks the repository on demand, and the automatic switch checks it at startup and hourly. A ZIP can declare an `updateRepository`. ZIPs without a repository can be updated with **Replace ZIP**. A replacement must use the same plugin ID. Browser changes take effect when the page reloads.

Plugins run with the permissions of Layzure’s app process. They can read app data and environment variables, call the network, and change the same-origin browser UI. Install code from publishers you trust. Automatic updates trust future changes from the same repository. Normal webmail sessions can use installed plugins, while the private dashboard controls installation, updates, and removal.

## Package layout

Put `layzure.json` at the repository or ZIP root. A GitHub-style ZIP with a single enclosing directory also works. Include bundled dependencies in the package. Layzure extracts the package and runs the declared modules directly.

```text
layzure.json
server.mjs
web/
  main.mjs
  style.css
```

```json
{
  "api": 1,
  "id": "activity-notes",
  "name": "Activity notes",
  "version": "1.0.0",
  "description": "Show a mailbox panel and record selected messages.",
  "browser": "web/main.mjs",
  "server": "server.mjs",
  "requests": ["/api/activity-notes"],
  "messageAction": "Record message",
  "jobs": [
    { "id": "daily-note", "schedule": "0 9 * * *" }
  ]
}
```

Set `api` to 1. IDs contain lowercase letters, numbers, and hyphens. Declare either entry point or both. The server entry point is required for request hooks, message actions, and jobs. Specify the optional `updateRepository` for ZIP distribution if repository updates are available. Each plugin gets a persistent directory in `LAYZURE_PLUGIN_DATA`. Removing a plugin unregisters its jobs and hooks and keeps its data for a later reinstall.

## Browser extension

Export `activate({ root, outlet, api, signal })`. The host supplies the mail dashboard element, a slot for plugin UI, an authenticated API helper, and an abort signal for teardown. Plugins can mount a panel in the provided slot, alter the live DOM, or link a packaged stylesheet. Return a cleanup function to undo DOM changes and unregister listeners when the view is closed. The API helper takes an API path without `/api/` and sends a GET or a JSON POST. Browser-visible files belong under `web/` and can be referenced with relative imports or `new URL('./style.css', import.meta.url)`.

```js
export async function activate({ outlet, api, signal }) {
  const { note } = await api('activity-notes')
  if (signal.aborted) return

  const panel = document.createElement('p')
  panel.textContent = note
  outlet.append(panel)
  return () => panel.remove()
}
```

## Server extension

Each handler runs in Node.js. The second argument to each handler provides `host`, `address`, `stateDir`, and `runtimeDir`. When an action runs in a webmail session or receives a mailbox password from the local dashboard, it also receives `password`. Scheduled jobs run independently of user sessions. A job that needs mailbox credentials can use operator-provisioned credentials in the app environment.

With `requests`, a plugin registers matching API paths and their descendants. Use a unique prefix for new endpoints or declare an existing mailbox API path to extend it. `beforeRequest(request, host)` can return an HTTP response to handle or override a request. `afterResponse({ request, response }, host)` can replace the response from Layzure or another plugin. Return `undefined` to keep normal processing or the current response. Before hooks run by plugin ID. After hooks run in reverse order. Request objects contain `method`, `path`, `query`, `headers`, and a UTF-8 `body` string. Responses contain `status`, `headers` as a map of names to arrays of values, and a UTF-8 `body`. The hook surface covers mailbox and integration routes. Setup, sign-in, and plugin management use separate handlers. Plugins can extend those mailbox behaviors without recompiling Go.

`onMessage(message, host)` handles the action shown under a message’s Integrations menu. It runs when a user selects the action and submits. The message contains the subject, sender, recipient, date, and body preview.

Export a `jobs` object keyed by the job IDs declared in the manifest. Use five-field cron expressions in UTC. The registry persists each job’s next run and last result. A plugin job can receive `scheduledAt` and `startedAt`. When Layzure restarts after a missed schedule, it runs one due occurrence and advances to the next scheduled time. Runs of the same job do not overlap. Handlers have up to 60 seconds to finish, so await your work before returning.

```js
import { appendFile } from 'node:fs/promises'
import { join } from 'node:path'

const notes = join(process.env.LAYZURE_PLUGIN_DATA, 'notes.jsonl')
const record = value => appendFile(notes, JSON.stringify(value) + '\n')

export function beforeRequest(request) {
  if (request.method !== 'GET' || request.path !== '/api/activity-notes') return
  return {
    status: 200,
    headers: { 'Content-Type': ['application/json'] },
    body: JSON.stringify({ note: 'Activity notes are enabled.' }),
  }
}

export function onMessage(message) {
  return record({ subject: message.subject, receivedAt: message.date })
}

export const jobs = {
  'daily-note': ({ scheduledAt }) => record({ dailyCheck: scheduledAt }),
}
```

If a browser plugin prevents the dashboard from opening, remove its registration through the private listener and reload the page. Use your configured local port.

```sh
curl -X POST http://localhost:1780/api/plugins/remove \
  -H 'Content-Type: application/json' \
  --data '{"id":"activity-notes"}'
```

Existing webhook manifests already installed or mounted under `integrations/` continue to work. New integrations can package a server module that sends a webhook from `onMessage` or from a scheduled job.
