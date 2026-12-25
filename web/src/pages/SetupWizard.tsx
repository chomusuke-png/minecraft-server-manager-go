import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom'
import { ApiError, api, type Instance, type Job, type PropertiesForm } from '../api'
import { DomainGuide, OpenPortCheck } from '../components/DomainPanel'
import { JobBanner } from '../components/JobBanner'
import { PlayitTunnel } from '../components/PlayitTunnel'
import { BannerEditor, type NewIcon } from '../components/ServerBanner'
import { ServerFields } from '../components/ServerFields'
import { useServerChoice } from '../components/useServerChoice'
import { WorldFields } from '../components/WorldFields'
import { setupDone } from '../components/helpers'
import { encodeMotd } from '../components/motd'
import { ErrorAlert } from '../components/ui'
import { useSession } from '../session'
import { useStream } from '../stream'

type Step = 'instance' | 'server' | 'world' | 'domain' | 'review'
type Phase = 'loading' | 'form' | 'installing' | 'done'

// los mismos caracteres que rechaza instance.ValidateName
const namePattern = /^[^\s/\\:]+$/
const domainPattern = /^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/i

function stepsFor(instance: Instance | null): Step[] {
  if (!instance) return ['instance', 'server', 'world', 'review']
  const steps: Step[] = []
  if (!instance.installed) steps.push('server')
  if (!instance.propertiesReady) steps.push('world')
  steps.push('review')
  return steps
}

export function SetupWizard() {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { name: resumeName } = useParams()

  const [instance, setInstance] = useState<Instance | null>(null)
  const [baseSteps, setSteps] = useState<Step[]>(stepsFor(null))
  const [stepIndex, setStepIndex] = useState(0)
  const [reached, setReached] = useState(0)
  const [phase, setPhase] = useState<Phase>(resumeName ? 'loading' : 'form')
  const [job, setJob] = useState<Job | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [invalid, setInvalid] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const [name, setName] = useState('')
  const [ram, setRam] = useState(0)
  const [tunnel, setTunnel] = useState('playit')
  const { admin } = useSession()
  const [playitLinked, setPlayitLinked] = useState(false)
  const [createTunnel, setCreateTunnel] = useState(true)
  const [domain, setDomain] = useState('')
  const [openPort, setOpenPort] = useState(false)
  const server = useServerChoice()
  const [world, setWorld] = useState<PropertiesForm | null>(null)
  const setMotd = useCallback((motd: string) => setWorld((current) => current && { ...current, motd }), [])
  const [icon, setIcon] = useState<NewIcon | null | undefined>()
  const [worldTypes, setWorldTypes] = useState<string[]>([])
  const [eula, setEula] = useState(false)

  // la instancia que se creo aca: al pasar su nombre a la URL no se vuelve a cargar
  const createdHere = useRef<string | null>(null)

  useEffect(() => {
    api.worldTypes().then(setWorldTypes, setError)
  }, [])

  useEffect(() => {
    if (admin) api.settings().then((settings) => setPlayitLinked(settings.playitLinked), () => undefined)
  }, [admin])

  useEffect(() => {
    if (!resumeName) {
      api.newPropertiesDefaults().then(setWorld, setError)
      return
    }
    if (createdHere.current === resumeName) return
    let cancelled = false
    Promise.all([api.instance(resumeName), api.propertiesDefaults(resumeName)]).then(
      ([found, defaults]) => {
        if (cancelled) return
        setInstance(found)
        setWorld(defaults)
        setSteps(stepsFor(found))
        setStepIndex(0)
        setReached(0)
        if (found.job?.state === 'running' && found.job.kind === 'install') {
          setJob(found.job)
          setPhase('installing')
        } else {
          setPhase('form')
        }
      },
      (err) => {
        if (cancelled) return
        setError(err)
        setPhase('form')
      },
    )
    return () => {
      cancelled = true
    }
  }, [resumeName])

  async function finish(finished: Job) {
    const fresh = await api.instance(finished.instance).catch(() => null)
    if (fresh) setInstance(fresh)
    if (finished.state === 'succeeded' && fresh && setupDone(fresh)) {
      setPhase('done')
      return
    }
    if (finished.error) setError(new ApiError(0, finished.error))
    const remaining = stepsFor(fresh)
    setSteps(remaining)
    setStepIndex(0)
    setReached(0)
    setPhase('form')
  }

  useStream(undefined, {
    onJob: (update) => {
      if (!job || update.id !== job.id) return
      setJob(update)
      if (update.state !== 'running') void finish(update)
    },
    onReconnect: () => {
      if (job?.state === 'running') void api.job(job.id).then((update) => {
        setJob(update)
        if (update.state !== 'running') void finish(update)
      })
    },
  })

  // si la tarea termino justo antes de conectar el stream, se ve aca
  useEffect(() => {
    if (phase !== 'installing' || !job) return
    void api.job(job.id).then((update) => {
      if (update.state !== 'running') void finish(update)
    }, () => {})
    // solo al entrar a la fase de instalacion
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [phase, job?.id])

  if (phase === 'loading') return <p className="shadow">{t('common.loading')}</p>
  if (resumeName && instance && phase === 'form' && setupDone(instance) && !job) {
    return <Navigate to={`/instances/${encodeURIComponent(instance.name)}`} replace />
  }
  if (error instanceof ApiError && error.status === 404) {
    return (
      <>
        <Link to="/" className="shadow">
          &lt; {t('detail.back')}
        </Link>
        <ErrorAlert error={error} />
      </>
    )
  }

  // el dominio va despues del mundo, que es donde se elige el puerto
  const steps = !instance && tunnel === 'domain' ? baseSteps.flatMap((item): Step[] => (item === 'review' ? ['domain', item] : [item])) : baseSteps
  const step = steps[stepIndex]
  const isLast = stepIndex === steps.length - 1
  const title = instance ? t('setup.titleResume', { name: instance.name }) : t('setup.title')

  function validate(step: Step): string {
    if (step === 'instance') {
      if (!name.trim()) return t('setup.nameRequired')
      if (!namePattern.test(name.trim())) return t('create.nameHint')
    }
    if (step === 'server' && !server.loader) return t('setup.serverRequired')
    if (step === 'server' && server.unsupportedMc) return t('setup.versionInvalid')
    if (step === 'domain' && !domainPattern.test(domain.trim())) return t('setup.domainInvalid')
    if (step === 'world' && world) {
      if (!(world.maxPlayers >= 1)) return t('setup.maxPlayersInvalid')
      if (!(world.port >= 1 && world.port <= 65535)) return t('setup.portInvalid')
    }
    if (step === 'review' && !eula && !instance?.eulaAccepted) return t('setup.eulaRequired')
    return ''
  }

  function next(event: FormEvent) {
    event.preventDefault()
    if (!isLast) {
      goTo(stepIndex + 1)
      return
    }
    // un cambio en un paso anterior pudo dejar mal otro: se revisan todos
    if (passes(0, steps.length)) void submit()
  }

  function passes(from: number, to: number): boolean {
    for (let index = from; index < to; index++) {
      const problem = validate(steps[index])
      if (problem) {
        setStepIndex(index)
        setInvalid(problem)
        return false
      }
    }
    setInvalid('')
    setError(null)
    return true
  }

  function goTo(index: number) {
    if (index > stepIndex && !passes(stepIndex, index)) return
    setInvalid('')
    setError(null)
    setStepIndex(index)
    setReached((current) => Math.max(current, index))
  }

  // la URL pasa a la de la instancia creada, para que al recargar se retome
  // desde ella. se hace cuando ya no queda nada en el aire
  function followURL(created: string) {
    if (resumeName !== created) navigate(`/instances/${encodeURIComponent(created)}/setup`, { replace: true })
  }

  async function submit() {
    setSubmitting(true)
    setError(null)
    let current = instance
    try {
      if (!current) {
        current = await api.createInstance(name.trim(), ram, tunnel, tunnel === 'domain' ? domain.trim() : '', tunnel === 'domain' && openPort)
        setInstance(current)
        createdHere.current = current.name
      }
      // antes de instalar: despues la instancia queda ocupada
      if (icon) current = await api.setIcon(current.name, icon.file)
      else if (icon === null && current.icon) current = await api.deleteIcon(current.name)
      setIcon(undefined)
      setInstance(current)
      const properties = world ? { ...world, motd: encodeMotd(world.motd) } : undefined
      if (!current.installed) {
        const started = await api.install(current.name, {
          ...server.choice,
          properties: current.propertiesReady ? undefined : properties,
          acceptEula: true,
        })
        setJob(started)
        setPhase('installing')
        followURL(current.name)
        return
      }
      if (!current.propertiesReady && properties) current = await api.writeProperties(current.name, properties)
      if (!current.eulaAccepted) current = await api.acceptEula(current.name)
      setInstance(current)
      setPhase('done')
      followURL(current.name)
    } catch (err) {
      setError(err)
      if (err instanceof ApiError && err.code.startsWith('instance.') && !current) setStepIndex(0)
      if (err instanceof ApiError && err.code.startsWith('settings.domain') && !current) setStepIndex(steps.indexOf('domain'))
      if (current && !instance) {
        // la instancia se creo pero lo demas fallo: ya no hay que crearla de nuevo
        setSteps(stepsFor(current))
        setStepIndex(Math.max(0, stepsFor(current).length - 1))
        setReached(Math.max(0, stepsFor(current).length - 1))
        followURL(current.name)
      }
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <>
      <Link to="/" className="shadow" style={{ width: 'fit-content' }}>
        &lt; {t('detail.back')}
      </Link>
      <h1 className="page-title" style={{ overflowWrap: 'anywhere' }}>
        {title}
      </h1>

      {phase === 'form' && (
        <ol className="stepper" aria-label={t('setup.steps')}>
          {steps.map((item, index) => (
            <li key={item} className={index === stepIndex ? 'current' : index <= reached ? 'done' : undefined} aria-current={index === stepIndex ? 'step' : undefined}>
              <button type="button" disabled={index > reached || index === stepIndex || submitting} onClick={() => goTo(index)}>
                {index + 1}. {t(`setup.step.${item}`)}
              </button>
            </li>
          ))}
        </ol>
      )}

      {phase === 'form' && (
        <form className="panel" onSubmit={next} onChange={() => setInvalid('')} noValidate>
          <div className="grass-edge" />
          <div className="section form">
            <div>
              <h2>{t(`setup.step.${step}`)}</h2>
              <p className="muted small" style={{ margin: '6px 0 0' }}>
                {t(`setup.intro.${step}`)}
              </p>
            </div>
            <ErrorAlert error={error ?? server.error} />

            {step === 'instance' && (
              <div className="grid-2">
                <div className="form-row">
                  <label htmlFor="new-name">{t('create.name')}</label>
                  <input id="new-name" className="field" value={name} onChange={(e) => setName(e.target.value)} autoFocus aria-describedby="new-name-hint" />
                  <span id="new-name-hint" className="muted small">
                    {t('create.nameHint')}
                  </span>
                </div>
                <div className="form-row">
                  <label htmlFor="new-ram">{t('create.ram')}</label>
                  <input id="new-ram" type="number" min={0} className="field" value={ram} onChange={(e) => setRam(Number(e.target.value))} aria-describedby="new-ram-hint" />
                  <span id="new-ram-hint" className="muted small">
                    {t('create.ramHint')}
                  </span>
                </div>
                <div className="form-row">
                  <label htmlFor="new-tunnel">{t('create.tunnel')}</label>
                  <select id="new-tunnel" className="field" value={tunnel} onChange={(e) => setTunnel(e.target.value)} aria-describedby="new-tunnel-hint">
                    <option value="playit">{t('tunnel.playit')}</option>
                    <option value="ngrok">{t('tunnel.ngrok')}</option>
                    <option value="domain">{t('tunnel.domain')}</option>
                    <option value="none">{t('tunnel.none')}</option>
                  </select>
                  <span id="new-tunnel-hint" className="muted small">
                    {t(tunnel === 'domain' ? 'create.domainHint' : 'create.tunnelHint')}
                  </span>
                </div>
              </div>
            )}

            {step === 'instance' && tunnel === 'playit' && playitLinked && (
              <label className="check">
                <input type="checkbox" checked={createTunnel} onChange={(e) => setCreateTunnel(e.target.checked)} />
                {t('create.playitTunnel')}
              </label>
            )}

            {step === 'server' && <ServerFields state={server} />}

            {step === 'world' && !world && <p className="muted">{t('common.loading')}</p>}
            {step === 'world' && world && (
              <>
                <div className="slot" role="group" aria-label={t('banner.label')}>
                  <BannerEditor
                    name={instance?.name ?? name.trim()}
                    icon={icon === undefined ? instance?.icon && api.iconURL(instance.name, instance.icon) : icon?.src}
                    motd={world.motd}
                    freeColors={(instance?.installed ? instance.loaderType : server.loader) === 'paper'}
                    onIcon={setIcon}
                    onMotd={setMotd}
                  />
                </div>
                <WorldFields instance={instance?.name} form={world} worldTypes={worldTypes} onChange={(patch) => setWorld({ ...world, ...patch })} />
                <p className="muted small" style={{ margin: 0 }}>
                  {t('setup.ownWorld')}
                </p>
              </>
            )}

            {step === 'domain' && world && <DomainStep domain={domain} port={world.port} openPort={openPort} onChange={setDomain} onOpenPort={setOpenPort} />}

            {step === 'review' && <Review domain={domain} instance={instance} name={name} ram={ram} tunnel={tunnel} steps={steps} server={server.choice} effectiveMc={server.effectiveMc} world={world} />}
            {step === 'review' && !instance?.eulaAccepted && (
              <label className="check">
                <input type="checkbox" checked={eula} onChange={(e) => setEula(e.target.checked)} />
                <span>
                  {t('setup.eula')}{' '}
                  <a href="https://aka.ms/MinecraftEULA" target="_blank" rel="noreferrer" style={{ color: 'var(--aqua)' }}>
                    {t('detail.eulaLink')}
                  </a>
                </span>
              </label>
            )}

            {invalid && (
              <p className="small" role="alert" style={{ color: 'var(--red)', margin: 0 }}>
                {invalid}
              </p>
            )}

            <div style={{ display: 'flex', justifyContent: 'space-between', gap: 10, flexWrap: 'wrap' }}>
              {stepIndex > 0 ? (
                <button type="button" className="btn" onClick={() => goTo(stepIndex - 1)}>
                  {t('setup.back')}
                </button>
              ) : (
                <Link className="btn" to={instance ? `/instances/${encodeURIComponent(instance.name)}` : '/'}>
                  {t('common.cancel')}
                </Link>
              )}
              <button type="submit" className="btn btn-green" disabled={submitting}>
                {isLast ? t(instance?.installed ? 'setup.finish' : instance ? 'install.submit' : 'setup.install') : t('setup.next')}
              </button>
            </div>
          </div>
        </form>
      )}

      {phase === 'installing' && job && (
        <div className="panel">
          <div className="grass-edge" />
          <div className="section">
            <h2>{t('setup.installingTitle')}</h2>
            <p className="muted small" style={{ margin: 0 }}>
              {t('setup.installingHint')}
            </p>
            <JobBanner job={job} />
          </div>
        </div>
      )}

      {phase === 'done' && instance && <Done instance={instance} tunnel={createdHere.current === instance.name && instance.tunnel === 'playit' && playitLinked && createTunnel} />}
    </>
  )
}

function DomainStep({
  domain,
  port,
  openPort,
  onChange,
  onOpenPort,
}: {
  domain: string
  port: number
  openPort: boolean
  onChange: (domain: string) => void
  onOpenPort: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const typed = domain.trim().toLowerCase()
  // se espera a que termine de escribir, para no pedir los de cada letra
  const [settled, setSettled] = useState(typed)
  useEffect(() => {
    const timer = setTimeout(() => setSettled(typed), 600)
    return () => clearTimeout(timer)
  }, [typed])

  return (
    <>
      <div className="form-row">
        <label htmlFor="new-domain">{t('settings.domain')}</label>
        <input
          id="new-domain"
          className="field"
          value={domain}
          onChange={(e) => onChange(e.target.value)}
          placeholder="survival.midominio.com"
          autoComplete="off"
          spellCheck={false}
          autoFocus
          aria-describedby="new-domain-hint"
        />
        <span id="new-domain-hint" className="muted small">
          {t('settings.domainHint')}
        </span>
      </div>
      <OpenPortCheck checked={openPort} onChange={onOpenPort} />
      {domainPattern.test(settled) && (
        <DomainGuide openPort={openPort} key={`${settled}:${port}`} load={() => api.newDomainRecords(settled, port)} onCheck={() => api.checkNewDomain(settled, port)} />
      )}
    </>
  )
}

function Review({
  domain,
  instance,
  name,
  ram,
  tunnel,
  steps,
  server,
  effectiveMc,
  world,
}: {
  domain: string
  instance: Instance | null
  name: string
  ram: number
  tunnel: string
  steps: Step[]
  server: { loaderType: string; mcVersion: string; loaderVersion: string; arclightBase: string }
  effectiveMc: string
  world: PropertiesForm | null
}) {
  const { t } = useTranslation()
  const ramText = (instance ? instance.ramGB : ram) > 0 ? t('common.gb', { value: instance ? instance.ramGB : ram }) : t('setup.ramGlobal')
  const difficulty = world ? t(`properties.difficulty.${world.hardcore ? 'hardcore' : world.difficulty}`) : ''

  return (
    <div className="slot" style={{ padding: '6px 12px' }}>
      <div className="kv review-row">
        <span className="muted">{t('setup.step.instance')}</span>
        <span>
          {instance?.name ?? name.trim()} · {ramText} · {t(`tunnel.${instance?.tunnel ?? tunnel}`)}
        </span>
      </div>
      {steps.includes('server') && (
        <div className="kv review-row">
          <span className="muted">{t('setup.step.server')}</span>
          <span>
            {server.loaderType} {server.mcVersion || effectiveMc || t('setup.latest')}
            {server.arclightBase ? ` · ${server.arclightBase}` : ''}
            {server.loaderVersion ? ` · ${server.loaderVersion}` : ''}
          </span>
        </div>
      )}
      {steps.includes('domain') && (
        <div className="kv review-row">
          <span className="muted">{t('setup.step.domain')}</span>
          <span>{domain.trim().toLowerCase()}</span>
        </div>
      )}
      {steps.includes('world') && world && (
        <div className="kv review-row">
          <span className="muted">{t('setup.step.world')}</span>
          <span>
            {difficulty} · {t(`properties.worldType.${world.worldType}`)} · {t('setup.players', { count: world.maxPlayers })} · :{world.port}
            {world.seed?.trim() ? ` · ${t('setup.seedShort', { seed: world.seed.trim() })}` : ''}
          </span>
        </div>
      )}
    </div>
  )
}

function Done({ instance, tunnel }: { instance: Instance; tunnel: boolean }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const [error, setError] = useState<unknown>(null)
  const [starting, setStarting] = useState(false)
  const page = `/instances/${encodeURIComponent(instance.name)}`

  async function start() {
    setStarting(true)
    setError(null)
    try {
      await api.start(instance.name)
      navigate(page)
    } catch (err) {
      setError(err)
      setStarting(false)
    }
  }

  return (
    <div className="panel">
      <div className="grass-edge" />
      <div className="section">
        <h2>{t('setup.doneTitle')}</h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('setup.doneText', { name: instance.name })}
        </p>
        {tunnel && <PlayitTunnel instance={instance} create />}
        <ErrorAlert error={error} />
        <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap' }}>
          <button type="button" className="btn btn-green" disabled={starting} onClick={() => void start()}>
            {t('setup.startNow')}
          </button>
          <Link className="btn" to={page}>
            {t('setup.goToInstance')}
          </Link>
        </div>
      </div>
    </div>
  )
}
