import { currentLanguage } from './i18n'

export type State = 'stopped' | 'starting' | 'running' | 'stopping' | 'restarting' | 'crashed'

export type Permission =
  | 'instance.view'
  | 'server.start'
  | 'server.stop'
  | 'server.restart'
  | 'stats.view'
  | 'console.read'
  | 'console.send'
  | 'players.manage'
  | 'instance.settings'
  | 'instance.tunnel'
  | 'properties.edit'
  | 'instance.install'
  | 'addons.manage'
  | 'files.view'
  | 'files.manage'
  | 'worlds.manage'
  | 'backups.create'
  | 'backups.manage'
  | 'tasks.manage'
  | 'instance.delete'

export interface Role {
  id: string
  name: string
  permissions: Permission[]
}

export interface PermissionInfo {
  id: Permission
  requires?: Permission
  runsCode?: boolean
}

export interface Me {
  username: string
  admin: boolean
  mustChange: boolean
  version: string
}

export interface Session {
  id: string
  current: boolean
  device: string
  ip: string
  opened?: string
  seen?: string
}

export interface Security {
  sessions: Session[]
  twoFactor: boolean
  recoveryLeft: number
}

export interface User {
  username: string
  admin: boolean
  mustChange: boolean
  instances: Record<string, string>
  twoFactor: boolean
}

export type Grants = Record<string, string>

export interface Crash {
  time: string
  code: string
  message: string
  final: boolean
  report?: string
  reason?: string
  has_log: boolean
  suspects?: Suspect[]
}

export interface Suspect {
  mod: string
  why: 'unsure' | 'worked' | 'needed' | 'protected' | 'limit' | 'failed'
  needed_by?: string[]
}

export interface Status {
  name: string
  state: State
  pid?: number
  started_at?: string
  restarts: number
  port?: number
  tunnel: { provider: string; address?: string; router?: 'open' | 'failed' | 'shared'; extra?: { number: number; protocol: 'TCP' | 'UDP' }[] }
  players: string[]
  max_players?: number
  memory_bytes?: number
  cpu_percent: number
  crash?: Crash
}

export interface ApiErrorBody {
  code: string
  params?: Record<string, unknown>
  message: string
}

export interface Alert {
  instance: string
  code: string
  params: Record<string, unknown>
}

export interface Job {
  id: string
  instance: string
  kind: 'install' | 'java' | 'download' | 'plugin' | 'mod' | 'backup' | 'backup-auto' | 'backup-pin' | 'backup-check' | 'backup-check-auto' | 'restore' | 'backup-delete' | 'world' | 'update'
  state: 'running' | 'succeeded' | 'failed'
  error?: ApiErrorBody
  warning?: ApiErrorBody
  progress?: { step?: 'download' | 'waiting' | 'warning' | 'restarting'; file: string; read: number; total: number }
  started_at: string
  finished_at?: string
}

export interface WorldInfo {
  days: number | null
  played: number | null
  difficulty?: 'peaceful' | 'easy' | 'normal' | 'hard'
  hardcore: boolean
  seed?: string
  version?: string
  lastPlayed?: string
}

export interface World extends WorldInfo {
  name: string
  active: boolean
  // falso si es el que se va a crear al iniciar
  exists: boolean
  bytes: number
  // lo abrio un Minecraft mas nuevo que el del servidor
  newer: boolean
}

export interface GameRule {
  name: string
  value: boolean | number
  // en el nether o el end vale otra cosa
  differs: boolean
}

export interface GameRules {
  running: boolean
  rules: GameRule[]
}

export interface PlayerSummary {
  uuid: string
  name: string
  lastSeen: string
  playTime: number
  deaths: number
  mobKills: number
  playerKills: number
}

export type StatGroup = 'mined' | 'crafted' | 'used' | 'broken' | 'killed' | 'killed_by'

export interface PlayerDetail extends PlayerSummary {
  counters: Record<string, number>
  top: Record<StatGroup, { id: string; name: string; count: number }[]>
}

export interface Instance {
  name: string
  loaderType?: string
  mcVersion?: string
  loaderVersion?: string
  ramGB: number
  effectiveRamGB: number
  tunnel: 'playit' | 'ngrok' | 'domain' | 'none'
  domain?: string
  domainReady: boolean
  tunnelAddress?: string
  openPort: boolean
  port?: number
  javaPath?: string
  installed: boolean
  propertiesReady: boolean
  eulaAccepted: boolean
  status: Status
  job?: Job
  lockedBy?: 'cli' | 'panel'
  permissions: Permission[]
  icon?: string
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
  seed?: string
}

export interface ServerChoice {
  loaderType: string
  mcVersion: string
  loaderVersion: string
  arclightBase: string
}

export interface DomainRecord {
  type: 'A' | 'SRV'
  name: string
  value: string
  priority?: number
  weight?: number
  port?: number
}

export interface PortUse {
  port: number
  usedBy?: 'instance' | 'program'
  instance?: string
}

export interface DomainRecords {
  port: number
  records: DomainRecord[]
  automatic?: boolean
  cloudflare?: {
    state?: 'current' | 'missing' | 'outdated' | 'conflict'
    found?: { type: string; name: string; value: string }[]
    error?: string
  }
}

export interface DomainStep {
  state: 'ok' | 'missing' | 'wrong' | 'proxied' | 'stopped' | 'unknown'
  found?: string
}

export interface DomainCheck {
  publicIP?: string
  address?: DomainStep
  service: DomainStep
  reach: DomainStep
}

export interface PlayitStatus {
  installed: boolean
  running: boolean
  claimURL?: string
  approved: boolean
  tunnels: number
}

export interface PlayitTunnel {
  state: 'unset' | 'none' | 'ready' | 'port' | 'disabled' | 'pending' | 'limit' | 'problem'
  managed: boolean
  webOnly: boolean
  reason?: string
  address?: string
  tunnelPort?: number
  port: number
}

export interface PlayitAgentTunnel {
  id: string
  name: string
  state: Exclude<PlayitTunnel['state'], 'unset' | 'none' | 'port'>
  port: number
  udp: boolean
  address: string
  server?: string
  voice?: boolean
}

export interface Textures {
  installed: boolean
  fire: boolean
  blocks: string[]
}

export interface Settings {
  javaPath: string
  ramGB: number
  language: string
  systemLanguage: string
  disableUpdateCheck: boolean
  ngrokTokenSet: boolean
  backupsPath: string
  defaultBackupsPath: string
  curseForgeKeySet: boolean
  cloudflareTokenSet: boolean
  playitLinked: boolean
  integrations: { id: string; enabled: boolean }[]
  playit: PlayitStatus
  ngrok: { installed: boolean }
}

export type SettingsPatch = Partial<Omit<Settings, 'ngrokTokenSet' | 'curseForgeKeySet' | 'cloudflareTokenSet' | 'playitLinked' | 'defaultBackupsPath' | 'integrations' | 'playit' | 'ngrok'>> & {
  disabledIntegrations?: string[]
  ngrokAuthToken?: string
  curseForgeKey?: string
  cloudflareToken?: string
}

export interface Addon {
  name: string
  enabled: boolean
  size: number
  modified: string
}

export type PluginSource = 'hangar' | 'modrinth' | 'spigot' | 'curseforge'

export interface PluginOrigin {
  source: PluginSource
  id: string
}

export interface PluginAddon extends Addon {
  title?: string
  version?: string
  origin?: PluginOrigin
}

export type AddonKind = 'plugins' | 'mods'

export type AddonAction = 'enable' | 'disable' | 'delete'

export interface Addons {
  kinds: AddonKind[]
  plugins: PluginAddon[]
  mods: PluginAddon[]
  pluginSearch: boolean
  modSearch: boolean
  integrations: Record<string, string>
}

export interface PluginHit {
  source: PluginSource
  id: string
  title: string
  description: string
  author?: string
  icon?: string
  url: string
  downloads: number
  installed: boolean
  installedVersion?: string
  compatible: boolean
  external: boolean
}

export interface PluginVersion {
  id: string
  name: string
  date: string
  channel?: string
  compatible: boolean
  installed?: boolean
  url?: string
}

export interface PluginResults {
  hits: PluginHit[]
  more: boolean
  curseforge?: 'no_key' | 'bad_key'
}

export interface FileEntry {
  name: string
  dir: boolean
  size: number
  modified: string
}

export interface FileText {
  content: string
  // con esto el panel sabe si otro lo cambio mientras se editaba
  modified: string
}

export interface Backup {
  id: string
  time: string
  kind: 'manual' | 'before-restore' | 'before-install' | 'scheduled'
  note?: string
  pinned?: boolean
  loaderType?: string
  mcVersion?: string
  loaderVersion?: string
  size: number
  added: number
  skipped?: string[]
}

export interface Backups {
  backups: Backup[]
  bytes: number
  keep: number
  next?: string
  checked?: string
  damaged: boolean
}

export type TaskAction = 'backup' | 'restart' | 'start' | 'stop' | 'command'

export interface TaskInput {
  action: TaskAction
  command?: string
  enabled: boolean
  every?: number
  at?: string
  days?: number[]
  warn?: number
  message?: string
}

export interface Task extends TaskInput {
  id: string
  next?: string
  last?: { time: string; state: 'done' | 'failed' | 'warning' | 'not-running' | 'already-running' | 'unchanged' | 'busy'; error?: string }
}

export interface Tasks {
  tasks: Task[]
  utcOffset: number
}

export interface BackupAddon {
  kind: AddonKind
  file: string
  enabled: boolean
  title?: string
  version?: string
  size: number
  saved: boolean
}

export interface BackupManifest {
  addons: BackupAddon[]
}

export interface PropertyEntry {
  key: string
  value: string
}

export interface ListedPlayer {
  name: string
  level?: number
  reason?: string
}

export interface Players {
  online: string[]
  ops: ListedPlayer[]
  banned: ListedPlayer[]
  whitelist: ListedPlayer[]
  whitelistEnabled: boolean
}

export type PlayerAction = 'kick' | 'ban' | 'pardon' | 'op' | 'deop' | 'whitelist-add' | 'whitelist-remove'

export interface UpdateInfo {
  current: string
  newer: boolean
  latest?: string
  url?: string
  // falso si hay que bajarla a mano
  canInstall: boolean
  job?: Job
  // cambia en cada arranque del panel
  boot: string
  result?: { version: string; failed: boolean }
}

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

let onUnauthorized: () => void = () => {}
export function setUnauthorizedHandler(handler: () => void) {
  onUnauthorized = handler
}

function withLanguage(path: string): string {
  const separator = path.includes('?') ? '&' : '?'
  return `${path}${separator}lang=${currentLanguage()}`
}

async function request<T>(method: string, path: string, body?: unknown, keepalive = false): Promise<T> {
  let response: Response
  const isForm = body instanceof FormData || body instanceof Blob
  try {
    response = await fetch(withLanguage(path), {
      method,
      credentials: 'same-origin',
      keepalive,
      headers: {
        // sin este header el panel rechaza todo lo que cambia algo (CSRF)
        'X-Requested-With': 'msm',
        // un FormData pone solo su Content-Type, con el separador de partes
        ...(body === undefined || isForm ? {} : { 'Content-Type': 'application/json' }),
      },
      body: body === undefined ? undefined : isForm ? body : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, { code: 'network', message: '' })
  }

  if (response.status === 204) return undefined as T

  const data = await response.json().catch(() => ({}))
  if (!response.ok) throw failure(path, response.status, data.error ?? { code: 'unknown', message: response.statusText })
  return data as T
}

function failure(path: string, status: number, body: ApiErrorBody): ApiError {
  if ((body.code === 'auth.required' || body.code === 'auth.password_change_required') && path !== '/api/me') onUnauthorized()
  return new ApiError(status, body)
}

// fetch no avisa cuanto lleva subido
function uploadFile<T>(path: string, file: File, onProgress: (sent: number) => void, signal: AbortSignal): Promise<T> {
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest()
    request.open('POST', withLanguage(path))
    request.setRequestHeader('X-Requested-With', 'msm')
    request.responseType = 'json'
    request.upload.onprogress = (event) => onProgress(Math.min(event.loaded, file.size))
    request.onerror = () => reject(new ApiError(0, { code: 'network', message: '' }))
    request.onabort = () => reject(new ApiError(0, { code: 'cancelled', message: '' }))
    request.onload = () => {
      if (request.status < 300) resolve(request.response as T)
      else reject(failure(path, request.status, request.response?.error ?? { code: 'unknown', message: request.statusText }))
    }
    signal.addEventListener('abort', () => request.abort())
    const form = new FormData()
    form.append('file', file, file.name)
    request.send(form)
  })
}

const encode = encodeURIComponent

const filesPath = (name: string, action: string, path: string) => `/api/instances/${encode(name)}/files${action}?path=${encode(path)}`

export const api = {
  setupStatus: () => request<{ needsSetup: boolean }>('GET', '/api/setup'),
  setup: (token: string, username: string, password: string) =>
    request<void>('POST', '/api/setup', { token, username, password }),
  login: (username: string, password: string, remember: boolean, code = '') =>
    request<{ username: string }>('POST', '/api/login', { username, password, remember, code }),
  logout: () => request<void>('POST', '/api/logout'),
  me: () => request<Me>('GET', '/api/me'),
  appearance: () => request<{ values: Record<string, string> | null }>('GET', '/api/me/appearance'),
  // con leaving termina aunque se cierre la pagina, que el navegador solo deja con
  // cuerpos chicos
  saveAppearance: (values: Record<string, string>, leaving: boolean) =>
    request<void>('PUT', '/api/me/appearance', { values }, leaving && JSON.stringify(values).length < 30_000),
  security: () => request<Security>('GET', '/api/me/security'),
  closeSession: (id: string) => request<void>('DELETE', `/api/me/sessions/${encode(id)}`),
  closeOtherSessions: () => request<void>('DELETE', '/api/me/sessions'),
  startTwoFactor: (password: string) => request<{ secret: string; qr: string[] }>('POST', '/api/me/two-factor', { password }),
  confirmTwoFactor: (code: string) => request<{ recoveryCodes: string[] }>('POST', '/api/me/two-factor/confirm', { code }),
  newRecoveryCodes: (password: string, code: string) => request<{ recoveryCodes: string[] }>('POST', '/api/me/two-factor/recovery', { password, code }),
  disableTwoFactor: (password: string, code: string) => request<void>('DELETE', '/api/me/two-factor', { password, code }),
  changePassword: (current: string, next: string) => request<void>('POST', '/api/me/password', { current, next }),

  users: () => request<User[]>('GET', '/api/users'),
  createUser: (user: { username: string; password: string; admin: boolean; instances: Grants }) => request<User>('POST', '/api/users', user),
  updateUser: (username: string, patch: { admin?: boolean; instances?: Grants; password?: string; removeTwoFactor?: boolean }) =>
    request<User>('PATCH', `/api/users/${encode(username)}`, patch),
  roles: () => request<{ roles: Role[]; permissions: PermissionInfo[] }>('GET', '/api/roles'),
  createRole: (role: { name: string; permissions: Permission[] }) => request<Role>('POST', '/api/roles', role),
  updateRole: (id: string, role: { name: string; permissions: Permission[] }) => request<Role>('PATCH', `/api/roles/${encode(id)}`, role),
  deleteRole: (id: string) => request<void>('DELETE', `/api/roles/${encode(id)}`),
  deleteUser: (username: string) => request<void>('DELETE', `/api/users/${encode(username)}`),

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
  newPropertiesDefaults: () => request<PropertiesForm>('GET', '/api/catalog/properties-defaults'),

  instances: () => request<Instance[]>('GET', '/api/instances'),
  instance: (name: string) => request<Instance>('GET', `/api/instances/${encode(name)}`),
  createInstance: (name: string, ramGB: number, tunnel: string, domain = '', openPort = false) =>
    request<Instance>('POST', '/api/instances', { name, ramGB, tunnel, domain, openPort }),
  port: (name: string, port?: number) => request<PortUse>('GET', `/api/instances/${encode(name)}/port${port ? `?port=${port}` : ''}`),
  newPort: (port?: number) => request<PortUse>('GET', `/api/catalog/port${port ? `?port=${port}` : ''}`),
  newDomainRecords: (domain: string, port: number) => request<DomainRecords>('GET', `/api/catalog/domain?domain=${encode(domain)}&port=${port}`),
  checkNewDomain: (domain: string, port: number) => request<DomainCheck>('POST', `/api/catalog/domain/check?domain=${encode(domain)}&port=${port}`),
  deleteInstance: (name: string, confirm: string) =>
    request<void>('DELETE', `/api/instances/${encode(name)}`, { confirm }),
  updateSettings: (name: string, settings: { ramGB?: number; tunnel?: string; domain?: string; tunnelAddress?: string; openPort?: boolean; port?: number }) =>
    request<Instance>('PATCH', `/api/instances/${encode(name)}/settings`, settings),
  install: (name: string, body: ServerChoice & { properties?: PropertiesForm; acceptEula?: boolean; skipBackup?: boolean }) =>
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
  setIcon: (name: string, icon: Blob) => request<Instance>('PUT', `/api/instances/${encode(name)}/icon`, icon),
  deleteIcon: (name: string) => request<Instance>('DELETE', `/api/instances/${encode(name)}/icon`),
  iconURL: (name: string, version: string) => `/api/instances/${encode(name)}/icon?v=${encode(version)}`,
  size: (name: string) => request<{ bytes: number }>('GET', `/api/instances/${encode(name)}/size`),
  world: (name: string) => request<WorldInfo>('GET', `/api/instances/${encode(name)}/world`),
  crash: (name: string) => request<{ source: string; text: string }>('GET', `/api/instances/${encode(name)}/crash`),
  events: (name: string) => request<ServerEvent[]>('GET', `/api/instances/${encode(name)}/events`),

  settings: () => request<Settings>('GET', '/api/settings'),
  updateGlobalSettings: (patch: SettingsPatch) => request<Settings>('PATCH', '/api/settings', patch),
  cloudflareZones: () => request<{ zones: string[] }>('GET', '/api/cloudflare/zones'),
  playitStatus: () => request<PlayitStatus>('GET', '/api/tunnels/playit'),
  playitTunnels: () => request<{ tunnels: PlayitAgentTunnel[] }>('GET', '/api/tunnels/playit/list'),
  playitTunnel: (name: string) => request<PlayitTunnel>('GET', `/api/instances/${encode(name)}/playit`),
  ensurePlayitTunnel: (name: string) => request<PlayitTunnel>('POST', `/api/instances/${encode(name)}/playit`),
  playitVoiceTunnel: (name: string, port: number) => request<{ address: string }>('POST', `/api/instances/${encode(name)}/playit/voice`, { port }),
  updateInfo: () => request<UpdateInfo>('GET', '/api/update'),
  startUpdate: (version: string) => request<Job>('POST', '/api/update', { version }),

  addons: (name: string) => request<Addons>('GET', `/api/instances/${encode(name)}/addons`),
  uploadAddons: (name: string, kind: AddonKind, files: File[]) => {
    const form = new FormData()
    for (const file of files) form.append('file', file, file.name)
    return request<Addons>('POST', `/api/instances/${encode(name)}/addons/${kind}`, form)
  },
  searchAddons: (name: string, kind: AddonKind, source: PluginSource, text: string, page: number) =>
    request<PluginResults>('GET', `/api/instances/${encode(name)}/${kind}/search?${new URLSearchParams({ source, q: text, page: String(page) })}`),
  addonVersions: (name: string, kind: AddonKind, source: PluginSource, id: string, all: boolean, page: number) =>
    request<{ versions: PluginVersion[]; more: boolean }>(
      'GET',
      `/api/instances/${encode(name)}/${kind}/${source}/${id}/versions?page=${page}${all ? '&all=1' : ''}`,
    ),
  installAddon: (name: string, kind: AddonKind, source: PluginSource, id: string, version?: string) =>
    request<Job>('POST', `/api/instances/${encode(name)}/${kind}/${source}/${id}/install${version ? `?version=${version}` : ''}`),
  toggleAddon: (name: string, kind: AddonKind, file: string, enabled: boolean) =>
    request<Addons>('PATCH', `/api/instances/${encode(name)}/addons/${kind}/${encode(file)}`, { enabled }),
  bulkAddons: (name: string, kind: AddonKind, action: AddonAction, files: string[]) =>
    request<Addons>('POST', `/api/instances/${encode(name)}/addons/${kind}/bulk`, { action, files }),
  deleteAddon: (name: string, kind: AddonKind, file: string) =>
    request<Addons>('DELETE', `/api/instances/${encode(name)}/addons/${kind}/${encode(file)}`),

  files: (name: string, path: string) => request<FileEntry[]>('GET', filesPath(name, '', path)),
  readFile: (name: string, path: string) => request<FileText>('GET', filesPath(name, '/content', path)),
  writeFile: (name: string, path: string, content: string, modified: string) =>
    request<FileText>('PUT', filesPath(name, '/content', path), { content, modified }),
  uploadFiles: (name: string, path: string, files: File[], overwrite: boolean) => {
    const form = new FormData()
    for (const file of files) form.append('file', file, file.name)
    return request<FileEntry[]>('POST', `${filesPath(name, '', path)}${overwrite ? '&overwrite=1' : ''}`, form)
  },
  deleteFile: (name: string, path: string) => request<void>('DELETE', filesPath(name, '', path)),
  fileURL: (name: string, path: string) => filesPath(name, '/download', path),

  domainRecords: (name: string) => request<DomainRecords>('GET', `/api/instances/${encode(name)}/domain`),
  applyDomain: (name: string, replace: boolean) => request<DomainRecords>('POST', `/api/instances/${encode(name)}/domain/records`, { replace }),
  checkDomain: (name: string) => request<DomainCheck>('POST', `/api/instances/${encode(name)}/domain/check`),
  worlds: (name: string) => request<World[]>('GET', `/api/instances/${encode(name)}/worlds`),
  createWorld: (name: string, world: { name: string; seed: string; worldType: string }) =>
    request<World[]>('POST', `/api/instances/${encode(name)}/worlds`, world),
  uploadWorld: (name: string, file: File, onProgress: (sent: number) => void, signal: AbortSignal) =>
    uploadFile<Job>(`/api/instances/${encode(name)}/worlds/upload`, file, onProgress, signal),
  useWorld: (name: string, world: string) => request<World[]>('POST', `/api/instances/${encode(name)}/worlds/${encode(world)}/use`),
  renameWorld: (name: string, world: string, next: string) =>
    request<World[]>('PATCH', `/api/instances/${encode(name)}/worlds/${encode(world)}`, { name: next }),
  deleteWorld: (name: string, world: string) => request<World[]>('DELETE', `/api/instances/${encode(name)}/worlds/${encode(world)}`),
  worldURL: (name: string, world: string) => `/api/instances/${encode(name)}/worlds/${encode(world)}/download`,
  rules: (name: string) => request<GameRules>('GET', `/api/instances/${encode(name)}/rules`),
  changeRules: (name: string, changes: Record<string, boolean | number>) => request<GameRules>('PATCH', `/api/instances/${encode(name)}/rules`, changes),
  backups: (name: string) => request<Backups>('GET', `/api/instances/${encode(name)}/backups`),
  backup: (name: string, id: string) => request<BackupManifest>('GET', `/api/instances/${encode(name)}/backups/${encode(id)}`),
  createBackup: (name: string, note: string) => request<Job>('POST', `/api/instances/${encode(name)}/backups`, { note }),
  restoreBackup: (name: string, id: string, skipMissing: boolean) =>
    request<Job>('POST', `/api/instances/${encode(name)}/backups/${encode(id)}/restore`, { skipMissing }),
  checkBackups: (name: string) => request<Job>('POST', `/api/instances/${encode(name)}/backups/check`),
  deleteBackup: (name: string, id: string) => request<Job>('DELETE', `/api/instances/${encode(name)}/backups/${encode(id)}`),
  pinBackup: (name: string, id: string, pinned: boolean) =>
    request<Job>('PATCH', `/api/instances/${encode(name)}/backups/${encode(id)}`, { pinned }),
  keepBackups: (name: string, keep: number) => request<{ keep: number }>('PATCH', `/api/instances/${encode(name)}/backups`, { keep }),
  tasks: (name: string) => request<Tasks>('GET', `/api/instances/${encode(name)}/tasks`),
  createTask: (name: string, task: TaskInput) => request<Tasks>('POST', `/api/instances/${encode(name)}/tasks`, task),
  updateTask: (name: string, id: string, task: TaskInput) => request<Tasks>('PUT', `/api/instances/${encode(name)}/tasks/${encode(id)}`, task),
  deleteTask: (name: string, id: string) => request<Tasks>('DELETE', `/api/instances/${encode(name)}/tasks/${encode(id)}`),
  backupURL: (name: string, id: string) => `/api/instances/${encode(name)}/backups/${encode(id)}/download`,

  properties: (name: string) => request<PropertyEntry[]>('GET', `/api/instances/${encode(name)}/properties`),
  updateProperties: (name: string, changes: Record<string, string>) =>
    request<PropertyEntry[]>('PATCH', `/api/instances/${encode(name)}/properties`, { changes }),
  players: (name: string) => request<Players>('GET', `/api/instances/${encode(name)}/players`),
  integrations: (name: string) => request<{ integrations: string[] }>('GET', `/api/instances/${encode(name)}/integrations`),
  integration: <T>(name: string, id: string) => request<T>('GET', `/api/instances/${encode(name)}/integrations/${encode(id)}`),
  runIntegration: <T>(name: string, id: string, action: string, input: object) =>
    request<T>('POST', `/api/instances/${encode(name)}/integrations/${encode(id)}/${encode(action)}`, input),
  integrationTabs: (name: string) => request<{ tabs: string[] }>('GET', `/api/instances/${encode(name)}/tabs`),
  integrationTab: <T>(name: string, id: string) => request<T>('GET', `/api/instances/${encode(name)}/tabs/${encode(id)}`),
  openIntegrationTab: (name: string, id: string) => request<{ url: string }>('POST', `/api/instances/${encode(name)}/tabs/${encode(id)}/open`),
  playerStats: (name: string) => request<{ players: PlayerSummary[] }>('GET', `/api/instances/${encode(name)}/stats`),
  playerDetail: (name: string, uuid: string) => request<PlayerDetail>('GET', `/api/instances/${encode(name)}/stats/${encode(uuid)}`),
  playerHeadURL: (name: string, player: string) => `/api/instances/${encode(name)}/players/${encode(player)}/head`,
  playerAction: (name: string, player: string, action: PlayerAction, reason = '') =>
    request<void>('POST', `/api/instances/${encode(name)}/players/${encode(player)}/${action}`, reason ? { reason } : undefined),
  job: (id: string) => request<Job>('GET', `/api/jobs/${encode(id)}`),
  machine: () => request<{ cpuPercent: number; memoryPercent: number }>('GET', '/api/machine'),
  disk: () => request<{ free: number; low: boolean }>('GET', '/api/disk'),
  textures: () => request<Textures>('GET', '/api/textures'),
  downloadTool: (tool: 'playit' | 'ngrok' | 'textures') => request<Job>('POST', `/api/tools/${tool}/download`),
}

// el stream no dice por que se corto
export function checkSession() {
  api.me().catch((err) => {
    if (err instanceof ApiError && err.code === 'auth.required') onUnauthorized()
  })
}

export function streamURL(): string {
  return withLanguage('/api/stream')
}
