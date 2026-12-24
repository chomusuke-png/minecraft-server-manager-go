import { type FormEvent, type ReactNode, useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance, type ListedPlayer, type PlayerAction, type Players } from '../api'
import { PlayerHead } from '../components/PlayerHead'
import { PlayerStats } from '../components/PlayerStats'
import { IntegrationWindow } from '../integrations/IntegrationWindow'
import { usePlayerTools } from '../integrations/usePlayerTools'
import { ErrorAlert, Modal } from '../components/ui'
import { can } from '../session'

// el servidor escribe ops.json y compañia un instante despues de recibir el
// comando, asi que las listas se vuelven a leer con un poco de margen
const refreshDelayMs = 800

// mismo formato que valida el backend: nombre de Java, con el prefijo opcional
// de Floodgate para los de Bedrock
const playerNamePattern = /^[.*]?[A-Za-z0-9_]{1,16}$/

type ReasonAction = Extract<PlayerAction, 'kick' | 'ban'>

// PlayersTab muestra quien esta conectado y las listas del servidor, con
// botones para los comandos de siempre. los comandos necesitan el servidor
// corriendo; las listas se leen igual con el servidor detenido
export function PlayersTab({ instance }: { instance: Instance }) {
  const { t } = useTranslation()
  const [players, setPlayers] = useState<Players | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [asking, setAsking] = useState<{ player: string; action: ReasonAction } | null>(null)
  const { tools, reload: reloadTools } = usePlayerTools(instance)
  // la integracion abierta y en que jugador
  const [tool, setTool] = useState<{ id: string; player: string } | null>(null)
  const running = instance.status.state === 'running'
  const online = instance.status.players

  const load = useCallback(() => api.players(instance.name).then(setPlayers, setError), [instance.name])
  // se recarga cuando alguien entra o sale, porque el estado en vivo ya lo avisa
  const onlineKey = online.join('\n')
  useEffect(() => {
    void load()
  }, [load, onlineKey])

  async function run(player: string, action: PlayerAction, reason = '') {
    setError(null)
    setBusy(true)
    try {
      await api.playerAction(instance.name, player, action, reason)
      await new Promise((resolve) => setTimeout(resolve, refreshDelayMs))
      await load()
    } catch (err) {
      setError(err)
    } finally {
      setBusy(false)
    }
  }

  const closeAsking = useCallback(() => setAsking(null), [])
  const closeTool = useCallback(() => {
    setTool(null)
    reloadTools()
  }, [reloadTools])

  if (!players) return error ? <ErrorAlert error={error} /> : <p className="shadow">{t('common.loading')}</p>

  const isOp = (name: string) => players.ops.some((op) => sameName(op.name, name))
  const isWhitelisted = (name: string) => players.whitelist.some((entry) => sameName(entry.name, name))
  const disabled = !running || busy
  const manage = can(instance, 'players.manage')
  // dar op equivale a mandar comandos
  const giveOp = can(instance, 'console.send')
  const tagsOf = (name: string) => tools.flatMap(({ tags }) => tags.get(name.toLowerCase()) ?? [])
  const toolButtons = (name: string) =>
    tools.map(({ id }) => (
      <button key={id} type="button" className="btn btn-small" aria-label={t(`${id}.players.open`, { player: name })} onClick={() => setTool({ id, player: name })}>
        {t(`${id}.players.button`)}
      </button>
    ))

  return (
    <>
      <ErrorAlert error={error} />
      {!running && manage && <div className="alert alert-warn">{t('players.startToAct')}</div>}

      <section className="panel">
        <div className="grass-edge" />
        <div className="section">
          <div className="kv">
            <h2>{t('players.online')}</h2>
            <span className="muted">
              {online.length}
              {instance.status.max_players ? ` / ${instance.status.max_players}` : ''}
            </span>
          </div>
          {online.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('side.noPlayers')}</p>}
          <div className="file-list">
            {online.map((player) => (
              <PlayerRow key={player} instance={instance} name={player} badges={[isOp(player) && t('players.badgeOp'), isWhitelisted(player) && t('players.badgeWhitelist'), ...tagsOf(player)]}>
                {toolButtons(player)}
                {manage && (
                  <>
                    <button type="button" className="btn btn-small" disabled={disabled} onClick={() => setAsking({ player, action: 'kick' })}>
                      {t('players.kick')}
                    </button>
                    <button type="button" className="btn btn-red btn-small" disabled={disabled} onClick={() => setAsking({ player, action: 'ban' })}>
                      {t('players.ban')}
                    </button>
                  </>
                )}
                {giveOp && (isOp(player) ? (
                  <button type="button" className="btn btn-small" disabled={disabled} onClick={() => void run(player, 'deop')}>
                    {t('players.deop')}
                  </button>
                ) : (
                  <button type="button" className="btn btn-small" disabled={disabled} onClick={() => void run(player, 'op')}>
                    {t('players.op')}
                  </button>
                ))}
                {manage && (isWhitelisted(player) ? (
                  <button type="button" className="btn btn-small" disabled={disabled} onClick={() => void run(player, 'whitelist-remove')}>
                    {t('players.whitelistRemove')}
                  </button>
                ) : (
                  <button type="button" className="btn btn-small" disabled={disabled} onClick={() => void run(player, 'whitelist-add')}>
                    {t('players.whitelistAdd')}
                  </button>
                ))}
              </PlayerRow>
            ))}
          </div>
        </div>
      </section>

      <PlayerStats instance={instance} />

      {manage && <AddPlayer giveOp={giveOp} disabled={disabled} onAction={(player, action) => (action === 'ban' ? setAsking({ player, action }) : void run(player, action))} />}

      <PlayerList instance={instance} title={t('players.ops')} empty={t('players.opsEmpty')} players={players.ops} badges={tagsOf} detail={(op) => (op.level ? t('players.level', { level: op.level }) : '')}>
        {(op) => (
          <>
            {toolButtons(op.name)}
            {giveOp && (
              <button type="button" className="btn btn-small" disabled={disabled} onClick={() => void run(op.name, 'deop')}>
                {t('players.deop')}
              </button>
            )}
          </>
        )}
      </PlayerList>

      <PlayerList instance={instance} title={t('players.banned')} empty={t('players.bannedEmpty')} players={players.banned} detail={(entry) => entry.reason ?? ''}>
        {(entry) => manage && (
          <button type="button" className="btn btn-green btn-small" disabled={disabled} onClick={() => void run(entry.name, 'pardon')}>
            {t('players.pardon')}
          </button>
        )}
      </PlayerList>

      <PlayerList
        instance={instance}
        title={t('players.whitelist')}
        empty={t('players.whitelistEmpty')}
        hint={players.whitelistEnabled ? t('players.whitelistOn') : t('players.whitelistOff')}
        players={players.whitelist}
        badges={tagsOf}
      >
        {(entry) => (
          <>
            {toolButtons(entry.name)}
            {manage && (
              <button type="button" className="btn btn-small" disabled={disabled} onClick={() => void run(entry.name, 'whitelist-remove')}>
                {t('players.whitelistRemove')}
              </button>
            )}
          </>
        )}
      </PlayerList>

      {tool && <IntegrationWindow id={tool.id} instance={instance} player={tool.player} onClose={closeTool} />}
      {asking && (
        <ReasonModal
          player={asking.player}
          action={asking.action}
          onClose={closeAsking}
          onConfirm={(reason) => {
            const { player, action } = asking
            setAsking(null)
            void run(player, action, reason)
          }}
        />
      )}
    </>
  )
}

// los nombres de Minecraft no distinguen mayusculas
function sameName(a: string, b: string): boolean {
  return a.toLowerCase() === b.toLowerCase()
}

function PlayerRow({ instance, name, badges = [], detail, children }: { instance: Instance; name: string; badges?: (string | false)[]; detail?: string; children: ReactNode }) {
  return (
    <div className="slot" style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 10, padding: '6px 10px 6px 6px' }}>
      <PlayerHead instance={instance} name={name} />
      <span style={{ flex: '1 1 160px', minWidth: 0, display: 'flex', flexDirection: 'column' }}>
        <span style={{ overflowWrap: 'anywhere' }}>
          {name}
          {badges.filter(Boolean).map((badge) => (
            <span key={badge as string} className="small" style={{ marginLeft: 8, color: 'var(--yellow)' }}>
              {badge}
            </span>
          ))}
        </span>
        {detail && <span className="muted small" style={{ overflowWrap: 'anywhere' }}>{detail}</span>}
      </span>
      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>{children}</div>
    </div>
  )
}

function PlayerList({
  instance,
  title,
  empty,
  hint,
  players,
  badges,
  detail,
  children,
}: {
  instance: Instance
  title: string
  empty: string
  hint?: string
  players: ListedPlayer[]
  badges?: (name: string) => string[]
  detail?: (player: ListedPlayer) => string
  children: (player: ListedPlayer) => ReactNode
}) {
  return (
    <section className="panel">
      <div className="section">
        <div className="kv">
          <h2>{title}</h2>
          <span className="muted">{players.length}</span>
        </div>
        {hint && <p className="muted small" style={{ margin: 0 }}>{hint}</p>}
        {players.length === 0 && <p className="muted" style={{ margin: 0 }}>{empty}</p>}
        <div className="file-list">
          {players.map((player) => (
            <PlayerRow key={player.name} instance={instance} name={player.name} badges={badges?.(player.name)} detail={detail?.(player)}>
              {children(player)}
            </PlayerRow>
          ))}
        </div>
      </div>
    </section>
  )
}

// AddPlayer sirve para los que no estan conectados: dar op, banear o sumar a la
// whitelist a alguien antes de que entre
function AddPlayer({ giveOp, disabled, onAction }: { giveOp: boolean; disabled: boolean; onAction: (player: string, action: 'op' | 'ban' | 'whitelist-add') => void }) {
  const { t } = useTranslation()
  const [name, setName] = useState('')
  const valid = playerNamePattern.test(name.trim())

  function act(action: 'op' | 'ban' | 'whitelist-add') {
    if (!valid) return
    onAction(name.trim(), action)
    setName('')
  }

  return (
    <section className="panel">
      <div className="section">
        <h2>{t('players.addTitle')}</h2>
        <form
          style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center' }}
          onSubmit={(event: FormEvent) => {
            event.preventDefault()
            act('whitelist-add')
          }}
        >
          <label htmlFor="player-name" className="visually-hidden">
            {t('players.name')}
          </label>
          <input
            id="player-name"
            className="field"
            style={{ flex: '1 1 200px', width: 'auto', minWidth: 0 }}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={t('players.name')}
            maxLength={17}
            autoComplete="off"
            spellCheck={false}
          />
          <button type="submit" className="btn btn-small" disabled={disabled || !valid}>
            {t('players.whitelistAdd')}
          </button>
          {giveOp && (
            <button type="button" className="btn btn-small" disabled={disabled || !valid} onClick={() => act('op')}>
              {t('players.op')}
            </button>
          )}
          <button type="button" className="btn btn-red btn-small" disabled={disabled || !valid} onClick={() => act('ban')}>
            {t('players.ban')}
          </button>
        </form>
        {name.trim() !== '' && !valid && <span className="muted small">{t('players.nameInvalid')}</span>}
      </div>
    </section>
  )
}

function ReasonModal({ player, action, onClose, onConfirm }: { player: string; action: ReasonAction; onClose: () => void; onConfirm: (reason: string) => void }) {
  const { t } = useTranslation()
  const [reason, setReason] = useState('')

  return (
    <Modal title={t(`players.${action}Title`, { name: player })} onClose={onClose}>
      <form
        className="form"
        onSubmit={(event) => {
          event.preventDefault()
          onConfirm(reason.trim())
        }}
      >
        <div className="form-row">
          <label htmlFor="player-reason">{t('players.reason')}</label>
          <input id="player-reason" className="field" value={reason} onChange={(e) => setReason(e.target.value)} maxLength={200} autoComplete="off" />
          <span className="muted small">{t('players.reasonHint')}</span>
        </div>
        <div style={{ display: 'flex', gap: 10, justifyContent: 'flex-end' }}>
          <button type="button" className="btn" onClick={onClose}>
            {t('common.cancel')}
          </button>
          <button type="submit" className={action === 'ban' ? 'btn btn-red' : 'btn btn-green'}>
            {t(`players.${action}`)}
          </button>
        </div>
      </form>
    </Modal>
  )
}
