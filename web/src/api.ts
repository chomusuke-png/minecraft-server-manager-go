import { currentLanguage } from './i18n'

// los tipos espejan las respuestas de internal/web

export type State = 'stopped' | 'starting' | 'running' | 'stopping' | 'restarting' | 'crashed'

// instance.view lo da cualquier rol; el resto se elige al armarlo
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
  // viene incluido, porque sin el no se podria usar
  requires?: Permission
  // equivale a darle el control de la maquina
  runsCode?: boolean
}

export interface Me {
  username: string
  admin: boolean
  // tiene una contraseña temporal: hasta cambiarla no puede hacer nada mas
  mustChange: boolean
  version: string
}

export interface User {
  username: string
  admin: boolean
  mustChange: boolean
  // el ID del rol en cada instancia
  instances: Record<string, string>
}

// el ID del rol en cada instancia. vacio es sin acceso
export type Grants = Record<string, string>

// la ultima caida. sin permiso de leer la consola llega sin motivo ni registro
export interface Crash {
  time: string
  code: string
  message: string
  // no se va a reiniciar solo
  final: boolean
  report?: string
  reason?: string
  has_log: boolean
  suspects?: Suspect[]
}

// un mod que parece ser solo de cliente y no se desactivo solo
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
  tunnel: { provider: string; address?: string }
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

// Alert es algo que noto una integracion, como que Chunky termino
export interface Alert {
  instance: string
  code: string
  params: Record<string, unknown>
}

export interface Job {
  id: string
  instance: string
  kind: 'install' | 'java' | 'download' | 'plugin' | 'mod' | 'backup' | 'backup-auto' | 'backup-pin' | 'restore' | 'backup-delete'
  state: 'running' | 'succeeded' | 'failed'
  error?: ApiErrorBody
  progress?: { file: string; read: number; total: number }
  started_at: string
  finished_at?: string
}

// WorldInfo son los datos del mundo. days y played (en segundos) son null si no
// hay mundo, y seed solo viene para quien puede editar server.properties
export interface WorldInfo {
  days: number | null
  played: number | null
  difficulty?: 'peaceful' | 'easy' | 'normal' | 'hard'
  hardcore: boolean
  seed?: string
}

// PlayerSummary es alguien que entro alguna vez al mundo. name esta vacio si no
// se sabe de quien es, y playTime va en segundos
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

// PlayerDetail lleva en counters los contadores del juego tal como los guarda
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
  // con que se entra cuando tunnel es domain
  domain?: string
  port?: number
  // solo si puede instalar: es una ruta de la maquina del panel
  javaPath?: string
  installed: boolean
  propertiesReady: boolean
  eulaAccepted: boolean
  status: Status
  job?: Job
  // otro proceso la esta usando, como el menu de consola
  lockedBy?: 'cli' | 'panel'
  // lo que puede hacer en ella la cuenta que esta usando el panel
  permissions: Permission[]
  // cambia cuando cambia el icono; no viene si no tiene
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
  // vacia deja que Minecraft elija una al azar
  seed?: string
}

export interface ServerChoice {
  loaderType: string
  mcVersion: string
  loaderVersion: string
  arclightBase: string
}

// un registro que hay que crear en el DNS del dominio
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
  // quien lo usa. no viene si esta libre
  usedBy?: 'instance' | 'program'
  // que instancia, si se la puede ver
  instance?: string
}

export interface DomainRecords {
  port: number
  records: DomainRecord[]
}

export interface DomainStep {
  state: 'ok' | 'missing' | 'wrong' | 'proxied' | 'stopped' | 'unknown'
  // lo que se encontro
  found?: string
}

export interface DomainCheck {
  publicIP: string
  address: DomainStep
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

// los bloques que se pueden poner de fondo
export interface Textures {
  installed: boolean
  // falta si se descargaron con una version anterior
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
  // vacia usa la de siempre
  backupsPath: string
  defaultBackupsPath: string
  curseForgeKeySet: boolean
  playit: PlayitStatus
  ngrok: { installed: boolean }
}

export type SettingsPatch = Partial<Omit<Settings, 'ngrokTokenSet' | 'curseForgeKeySet' | 'defaultBackupsPath' | 'playit' | 'ngrok'>> & {
  ngrokAuthToken?: string
  curseForgeKey?: string
}

export interface Addon {
  name: string
  enabled: boolean
  size: number
  modified: string
}

export type PluginSource = 'hangar' | 'modrinth' | 'spigot' | 'curseforge'

// de donde se instalo un plugin o mod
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
  // si se pueden buscar plugins para esta instancia, y mods
  pluginSearch: boolean
  modSearch: boolean
  // que integracion usa cada .jar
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
  // si declara funcionar en la version del servidor
  compatible: boolean
  // solo se baja del sitio de su autor
  external: boolean
}

export interface PluginVersion {
  id: string
  name: string
  date: string
  channel?: string
  compatible: boolean
  // solo se sabe en los mods bajados del buscador
  installed?: boolean
  // donde bajarla con el navegador, si el panel no puede
  url?: string
}

export interface PluginResults {
  hits: PluginHit[]
  more: boolean
  // solo en CurseForge, si no se pudo buscar por la clave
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

// una copia de la instancia
export interface Backup {
  id: string
  time: string
  kind: 'manual' | 'before-restore' | 'before-install' | 'scheduled'
  note?: string
  // no se borra sola
  pinned?: boolean
  loaderType?: string
  mcVersion?: string
  loaderVersion?: string
  // lo que ocupa restaurada, y lo que sumo a las que ya habia
  size: number
  added: number
  // archivos que el servidor tenia tomados y no se pudieron leer
  skipped?: string[]
}

export interface Backups {
  backups: Backup[]
  bytes: number
  // cuantas automaticas se conservan de cada tipo. 0 es todas
  keep: number
  // cuando toca la proxima programada
  next?: string
}

export type TaskAction = 'backup' | 'restart' | 'start' | 'stop' | 'command'

// TaskInput lleva every (en minutos) o at ("04:30", en la hora de la maquina del
// panel), nunca los dos
export interface TaskInput {
  action: TaskAction
  command?: string
  enabled: boolean
  every?: number
  at?: string
  // 0 es domingo. vacio es todos los dias
  days?: number[]
  // con cuantos minutos de anticipacion se avisa en el chat
  warn?: number
  // lo que dice el aviso. vacio es el de siempre
  message?: string
}

export interface Task extends TaskInput {
  id: string
  // no viene si esta desactivada
  next?: string
  last?: { time: string; state: 'done' | 'failed' | 'not-running' | 'already-running' | 'unchanged' | 'busy'; error?: string }
}

export interface Tasks {
  tasks: Task[]
  // la zona horaria de la maquina del panel, en minutos
  utcOffset: number
}

export interface BackupAddon {
  kind: AddonKind
  file: string
  enabled: boolean
  title?: string
  version?: string
  size: number
  // si va en la copia, o se vuelve a bajar al restaurar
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

// cuando una request responde que hace falta sesion, o cambiar una contraseña
// temporal, la app vuelve a revisar con quien esta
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
  // archivos: van tal cual, y el navegador les pone su Content-Type
  const isForm = body instanceof FormData || body instanceof Blob
  try {
    response = await fetch(withLanguage(path), {
      method,
      credentials: 'same-origin',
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
  if (!response.ok) {
    const error = new ApiError(response.status, data.error ?? { code: 'unknown', message: response.statusText })
    if ((error.code === 'auth.required' || error.code === 'auth.password_change_required') && path !== '/api/me') onUnauthorized()
    throw error
  }
  return data as T
}

const encode = encodeURIComponent

const filesPath = (name: string, action: string, path: string) => `/api/instances/${encode(name)}/files${action}?path=${encode(path)}`

export const api = {
  setupStatus: () => request<{ needsSetup: boolean }>('GET', '/api/setup'),
  setup: (token: string, username: string, password: string) =>
    request<void>('POST', '/api/setup', { token, username, password }),
  login: (username: string, password: string, remember: boolean) =>
    request<{ username: string }>('POST', '/api/login', { username, password, remember }),
  logout: () => request<void>('POST', '/api/logout'),
  me: () => request<Me>('GET', '/api/me'),
  changePassword: (current: string, next: string) => request<void>('POST', '/api/me/password', { current, next }),

  users: () => request<User[]>('GET', '/api/users'),
  createUser: (user: { username: string; password: string; admin: boolean; instances: Grants }) => request<User>('POST', '/api/users', user),
  updateUser: (username: string, patch: { admin?: boolean; instances?: Grants; password?: string }) =>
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
  createInstance: (name: string, ramGB: number, tunnel: string, domain = '') =>
    request<Instance>('POST', '/api/instances', { name, ramGB, tunnel, domain }),
  // si un puerto esta libre o, sin decir cual, uno libre al azar
  port: (name: string, port?: number) => request<PortUse>('GET', `/api/instances/${encode(name)}/port${port ? `?port=${port}` : ''}`),
  // los de una instancia que todavia no existe
  newPort: (port?: number) => request<PortUse>('GET', `/api/catalog/port${port ? `?port=${port}` : ''}`),
  newDomainRecords: (domain: string, port: number) => request<DomainRecords>('GET', `/api/catalog/domain?domain=${encode(domain)}&port=${port}`),
  checkNewDomain: (domain: string, port: number) => request<DomainCheck>('POST', `/api/catalog/domain/check?domain=${encode(domain)}&port=${port}`),
  deleteInstance: (name: string, confirm: string) =>
    request<void>('DELETE', `/api/instances/${encode(name)}`, { confirm }),
  updateSettings: (name: string, settings: { ramGB?: number; tunnel?: string; domain?: string; port?: number }) =>
    request<Instance>('PATCH', `/api/instances/${encode(name)}/settings`, settings),
  // con properties y acceptEula la instancia queda lista para arrancar al terminar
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
  playitStatus: () => request<PlayitStatus>('GET', '/api/tunnels/playit'),
  updateInfo: () => request<UpdateInfo>('GET', '/api/update'),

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
  checkDomain: (name: string) => request<DomainCheck>('POST', `/api/instances/${encode(name)}/domain/check`),
  backups: (name: string) => request<Backups>('GET', `/api/instances/${encode(name)}/backups`),
  backup: (name: string, id: string) => request<BackupManifest>('GET', `/api/instances/${encode(name)}/backups/${encode(id)}`),
  createBackup: (name: string, note: string) => request<Job>('POST', `/api/instances/${encode(name)}/backups`, { note }),
  restoreBackup: (name: string, id: string, skipMissing: boolean) =>
    request<Job>('POST', `/api/instances/${encode(name)}/backups/${encode(id)}/restore`, { skipMissing }),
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
  // el ID de las que se pueden usar
  integrations: (name: string) => request<{ integrations: string[] }>('GET', `/api/instances/${encode(name)}/integrations`),
  // que devuelve cada una lo sabe su ventana
  integration: <T>(name: string, id: string) => request<T>('GET', `/api/instances/${encode(name)}/integrations/${encode(id)}`),
  runIntegration: <T>(name: string, id: string, action: string, input: object) =>
    request<T>('POST', `/api/instances/${encode(name)}/integrations/${encode(id)}/${encode(action)}`, input),
  // las que suman una pestaña, y lo que hay en ella. lo ve quien ve los jugadores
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

// checkSession avisa si la sesion ya no vale. el stream no dice por que se corto
export function checkSession() {
  api.me().catch((err) => {
    if (err instanceof ApiError && err.code === 'auth.required') onUnauthorized()
  })
}

// streamURL es la URL de los avisos en vivo, con el idioma de los mensajes
export function streamURL(): string {
  return withLanguage('/api/stream')
}
