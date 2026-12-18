import { currentLanguage } from './i18n'

// los tipos espejan las respuestas de internal/web

export type State = 'stopped' | 'starting' | 'running' | 'stopping' | 'restarting' | 'crashed'

export interface Status {
  name: string
  state: State
  pid?: number
  started_at?: string
  restarts: number
  port?: number
  tunnel: { provider: string; address?: string }
}

export interface ApiErrorBody {
  code: string
  params?: Record<string, unknown>
  message: string
}

export interface Job {
  id: string
  instance: string
  kind: 'install' | 'java' | 'download'
  state: 'running' | 'succeeded' | 'failed'
  error?: ApiErrorBody
  started_at: string
  finished_at?: string
}

export interface Instance {
  name: string
  loaderType?: string
  mcVersion?: string
  loaderVersion?: string
  ramGB: number
  effectiveRamGB: number
  backupKeepMin: number
  tunnel: 'playit' | 'ngrok' | 'none'
  port?: number
  javaPath: string
  installed: boolean
  propertiesReady: boolean
  eulaAccepted: boolean
  status: Status
  job?: Job
}

export interface Line {
  seq: number
  time: string
  text: string
}

export interface ServerEvent {
  time: string
  instance: string
  code: string
  params?: Record<string, unknown>
  message: string
}

export interface Loader {
  type: string
  label: string
  supports: string
}

export interface LoaderVersions {
  latest: string
  stable: string
  default: string
  known: string[]
}

export interface PropertiesForm {
  motd: string
  difficulty: string
  hardcore: boolean
  worldType: string
  maxPlayers: number
  onlineMode: boolean
  port: number
}

export interface PlayitStatus {
  installed: boolean
  running: boolean
  claimURL?: string
  approved: boolean
  tunnels: number
}

export interface Settings {
  javaPath: string
  ramGB: number
  backupRetentionDays: number
  backupKeepMin: number
  language: string
  disableUpdateCheck: boolean
  ngrokTokenSet: boolean
  playit: PlayitStatus
  ngrok: { installed: boolean }
}

export type SettingsPatch = Partial<Omit<Settings, 'ngrokTokenSet' | 'playit' | 'ngrok'>> & { ngrokAuthToken?: string }

export class ApiError extends Error {
  status: number
  code: string
  params?: Record<string, unknown>

  constructor(status: number, body: ApiErrorBody) {
    super(body.message)
    this.status = status
    this.code = body.code
    this.params = body.params
  }
}

// cuando una request responde que hace falta sesion, la app vuelve al login
let onUnauthorized: () => void = () => {}
export function setUnauthorizedHandler(handler: () => void) {
  onUnauthorized = handler
}

function withLanguage(path: string): string {
  const separator = path.includes('?') ? '&' : '?'
  return `${path}${separator}lang=${currentLanguage()}`
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let response: Response
  try {
    response = await fetch(withLanguage(path), {
      method,
      credentials: 'same-origin',
      headers: {
        // sin este header el panel rechaza todo lo que cambia algo (CSRF)
        'X-Requested-With': 'msm',
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, { code: 'network', message: '' })
  }

  if (response.status === 204) return undefined as T

  const data = await response.json().catch(() => ({}))
  if (!response.ok) {
    const error = new ApiError(response.status, data.error ?? { code: 'unknown', message: response.statusText })
    if (error.code === 'auth.required' && path !== '/api/me') onUnauthorized()
    throw error
  }
  return data as T
}

const encode = encodeURIComponent

export const api = {
  setupStatus: () => request<{ needsSetup: boolean }>('GET', '/api/setup'),
  setup: (token: string, username: string, password: string) =>
    request<void>('POST', '/api/setup', { token, username, password }),
  login: (username: string, password: string, remember: boolean) =>
    request<{ username: string }>('POST', '/api/login', { username, password, remember }),
  logout: () => request<void>('POST', '/api/logout'),
  me: () => request<{ username: string; version: string }>('GET', '/api/me'),

  loaders: () => request<Loader[]>('GET', '/api/catalog/loaders'),
  mcVersions: (loader: string) =>
    request<{ stable: string[]; known: string[] }>('GET', `/api/catalog/loaders/${encode(loader)}/mc-versions`),
  loaderVersions: (loader: string, mc: string, base = '') =>
    request<LoaderVersions>(
      'GET',
      `/api/catalog/loaders/${encode(loader)}/mc-versions/${encode(mc)}/versions${base ? `?base=${encode(base)}` : ''}`,
    ),
  arclightBases: (mc: string) => request<{ base: string; label: string }[]>('GET', `/api/catalog/arclight/${encode(mc)}/bases`),
  worldTypes: () => request<string[]>('GET', '/api/catalog/world-types'),

  instances: () => request<Instance[]>('GET', '/api/instances'),
  instance: (name: string) => request<Instance>('GET', `/api/instances/${encode(name)}`),
  createInstance: (name: string, ramGB: number, tunnel: string) =>
    request<Instance>('POST', '/api/instances', { name, ramGB, tunnel }),
  deleteInstance: (name: string, confirm: string) =>
    request<void>('DELETE', `/api/instances/${encode(name)}`, { confirm }),
  updateSettings: (name: string, settings: { ramGB?: number; backupKeepMin?: number; tunnel?: string; port?: number }) =>
    request<Instance>('PATCH', `/api/instances/${encode(name)}/settings`, settings),
  install: (name: string, body: { loaderType: string; mcVersion: string; loaderVersion: string; arclightBase: string }) =>
    request<Job>('POST', `/api/instances/${encode(name)}/install`, body),
  repairJava: (name: string) => request<Job>('POST', `/api/instances/${encode(name)}/java/repair`),
  propertiesDefaults: (name: string) => request<PropertiesForm>('GET', `/api/instances/${encode(name)}/properties/defaults`),
  writeProperties: (name: string, form: PropertiesForm) =>
    request<Instance>('POST', `/api/instances/${encode(name)}/properties`, form),
  acceptEula: (name: string) => request<Instance>('POST', `/api/instances/${encode(name)}/eula`, { accepted: true }),

  start: (name: string, ignoreJavaMismatch = false) =>
    request<Status>('POST', `/api/instances/${encode(name)}/start`, ignoreJavaMismatch ? { ignoreJavaMismatch } : undefined),
  stop: (name: string) => request<Status>('POST', `/api/instances/${encode(name)}/stop`),
  restart: (name: string) => request<Status>('POST', `/api/instances/${encode(name)}/restart`),
  command: (name: string, command: string) => request<void>('POST', `/api/instances/${encode(name)}/command`, { command }),
  logs: (name: string, after = 0) => request<Line[]>('GET', `/api/instances/${encode(name)}/logs?after=${after}`),
  events: (name: string) => request<ServerEvent[]>('GET', `/api/instances/${encode(name)}/events`),

  settings: () => request<Settings>('GET', '/api/settings'),
  updateGlobalSettings: (patch: SettingsPatch) => request<Settings>('PATCH', '/api/settings', patch),
  playitStatus: () => request<PlayitStatus>('GET', '/api/tunnels/playit'),
  downloadTool: (tool: 'playit' | 'ngrok') => request<Job>('POST', `/api/tools/${tool}/download`),
}

// streamURL es la URL de los avisos en vivo, con el idioma de los mensajes
export function streamURL(instance?: string): string {
  return withLanguage(instance ? `/api/stream?instance=${encode(instance)}` : '/api/stream')
}
