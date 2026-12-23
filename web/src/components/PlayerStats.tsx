import { useCallback, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { api, type Instance, type PlayerDetail, type PlayerSummary, type StatGroup } from '../api'
import { duration } from './helpers'
import { PixelIcon } from './PixelIcon'
import { PlayerHead } from './PlayerHead'
import { ErrorAlert, Modal } from './ui'

const orders = {
  playTime: (player: PlayerSummary) => player.playTime,
  deaths: (player: PlayerSummary) => player.deaths,
  mobKills: (player: PlayerSummary) => player.mobKills,
  playerKills: (player: PlayerSummary) => player.playerKills,
  lastSeen: (player: PlayerSummary) => Date.parse(player.lastSeen),
}
type Order = keyof typeof orders

const pageSize = 10

// PlayerStats son todos los que entraron alguna vez al mundo. sale de lo ultimo
// que guardo el juego, que lo hace cada pocos minutos y cuando alguien sale
export function PlayerStats({ instance }: { instance: Instance }) {
  const { t, i18n } = useTranslation()
  const [players, setPlayers] = useState<PlayerSummary[] | null>(null)
  const [error, setError] = useState<unknown>(null)
  const [order, setOrder] = useState<Order>('playTime')
  const [shown, setShown] = useState(pageSize)
  const [open, setOpen] = useState<PlayerSummary | null>(null)
  const close = useCallback(() => setOpen(null), [])
  const online = instance.status.players
  const onlineKey = online.join('\n')
  const { name } = instance

  useEffect(() => {
    let current = true
    api.playerStats(name).then(
      (found) => {
        if (!current) return
        setPlayers(found.players)
        setError(null)
      },
      (err) => current && setError(err),
    )
    return () => {
      current = false
    }
  }, [name, onlineKey])

  const sorted = [...(players ?? [])].sort((a, b) => orders[order](b) - orders[order](a))
  const isOnline = (player: PlayerSummary) => player.name !== '' && online.includes(player.name)

  function summary(player: PlayerSummary): string {
    const parts = [duration(player.playTime), t('stats.deathCount', { count: player.deaths })]
    if (order === 'mobKills') parts.push(t('stats.mobCount', { count: player.mobKills }))
    if (order === 'playerKills') parts.push(t('stats.playerCount', { count: player.playerKills }))
    parts.push(isOnline(player) ? t('stats.onlineNow') : ago(player.lastSeen, i18n.language))
    return parts.join(' · ')
  }

  return (
    <section className="panel">
      <div className="section">
        <div className="kv" style={{ alignItems: 'center', flexWrap: 'wrap' }}>
          <h2>{t('stats.title')}</h2>
          {sorted.length > 1 && (
            <select className="field stats-order" aria-label={t('stats.order')} value={order} onChange={(event) => setOrder(event.target.value as Order)}>
              {(Object.keys(orders) as Order[]).map((item) => (
                <option key={item} value={item}>
                  {t(`stats.order.${item}`)}
                </option>
              ))}
            </select>
          )}
        </div>
        <ErrorAlert error={error} />
        {!players && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
        {players?.length === 0 && <p className="muted" style={{ margin: 0 }}>{t('stats.empty')}</p>}
        <div className="file-list">
          {sorted.slice(0, shown).map((player) => (
            <button key={player.uuid} type="button" className="slot stats-row" onClick={() => setOpen(player)}>
              <PlayerHead key={player.name} instance={instance} name={player.name} />
              <span>
                <span>{playerName(player, t('stats.unknown'))}</span>
                <span className="muted small">{summary(player)}</span>
              </span>
            </button>
          ))}
        </div>
        {sorted.length > shown && (
          <button type="button" className="btn btn-small" style={{ alignSelf: 'flex-start' }} onClick={() => setShown(shown + pageSize)}>
            {t('stats.more', { count: sorted.length - shown })}
          </button>
        )}
      </div>
      {open && <PlayerStatsModal instance={instance} player={open} online={isOnline(open)} onClose={close} />}
    </section>
  )
}

function playerName(player: PlayerSummary, unknown: string): string {
  return player.name || `${unknown} (${player.uuid.slice(0, 8)})`
}

// ago da cuanto hace de una fecha: "hace 5 minutos", "ayer"
function ago(date: string, language: string): string {
  const format = new Intl.RelativeTimeFormat(language, { numeric: 'auto' })
  const seconds = Math.max(0, (Date.now() - Date.parse(date)) / 1000)
  const units: [Intl.RelativeTimeFormatUnit, number][] = [['year', 31536000], ['month', 2592000], ['day', 86400], ['hour', 3600], ['minute', 60]]
  for (const [unit, size] of units) {
    if (seconds >= size) return format.format(-Math.floor(seconds / size), unit)
  }
  return format.format(0, 'minute')
}

// de que contadores del juego sale cada forma de viajar
const travels = {
  walk: ['walk_one_cm', 'crouch_one_cm'],
  sprint: ['sprint_one_cm'],
  swim: ['swim_one_cm', 'walk_under_water_one_cm', 'walk_on_water_one_cm'],
  climb: ['climb_one_cm'],
  fly: ['fly_one_cm'],
  elytra: ['aviate_one_cm'],
  boat: ['boat_one_cm'],
  minecart: ['minecart_one_cm'],
  horse: ['horse_one_cm'],
  animals: ['pig_one_cm', 'strider_one_cm', 'happy_ghast_one_cm', 'nautilus_one_cm'],
}

const daily = {
  jumps: 'jump',
  sleeps: 'sleep_in_bed',
  fish: 'fish_caught',
  bred: 'animals_bred',
  trades: 'traded_with_villager',
  chests: 'open_chest',
  enchants: 'enchant_item',
  raids: 'raid_win',
}

const groups: StatGroup[] = ['mined', 'crafted', 'used', 'broken', 'killed', 'killed_by']

function PlayerStatsModal({ instance, player, online, onClose }: { instance: Instance; player: PlayerSummary; online: boolean; onClose: () => void }) {
  const { t, i18n } = useTranslation()
  const [detail, setDetail] = useState<PlayerDetail | null>(null)
  const [error, setError] = useState<unknown>(null)
  const { language } = i18n

  useEffect(() => {
    let current = true
    api.playerDetail(instance.name, player.uuid).then(
      (found) => current && setDetail(found),
      (err) => current && setError(err),
    )
    return () => {
      current = false
    }
  }, [instance.name, player.uuid, language])

  const number = (value: number, digits = 0) => value.toLocaleString(language, { maximumFractionDigits: digits })
  // el juego la guarda en centimetros
  const distance = (cm: number) => (cm >= 100000 ? `${number(cm / 100000, 1)} km` : `${number(cm / 100)} m`)
  const counter = (key: string) => detail?.counters[key] ?? 0

  const trips = Object.entries(travels)
    .map(([key, counters]) => ({ key, cm: counters.reduce((sum, item) => sum + counter(item), 0) }))
    .filter((trip) => trip.cm > 0)
    .sort((a, b) => b.cm - a.cm)
  const habits = Object.entries(daily).filter(([, key]) => counter(key) > 0)

  return (
    <Modal
      wide
      title={playerName(player, t('stats.unknown'))}
      actions={
        <button type="button" className="toast-close" aria-label={t('common.close')} onClick={onClose}>
          <PixelIcon name="close" />
        </button>
      }
      onClose={onClose}
    >
      <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
        <PlayerHead instance={instance} name={player.name} />
        <span className="muted">{online ? t('stats.onlineNow') : t('stats.lastSeen', { ago: ago(player.lastSeen, language) })}</span>
      </div>
      <ErrorAlert error={error} />
      {!detail && !error && <p className="muted" style={{ margin: 0 }}>{t('common.loading')}</p>}
      {detail && (
        <>
          <div className="stats-tiles">
            <Tile label={t('stats.order.playTime')} value={duration(detail.playTime)} />
            <Tile label={t('stats.order.deaths')} value={number(detail.deaths)} />
            <Tile label={t('stats.sinceDeath')} value={detail.deaths > 0 ? duration(Math.floor(counter('time_since_death') / 20)) : '—'} />
            <Tile label={t('stats.order.mobKills')} value={number(detail.mobKills)} />
            <Tile label={t('stats.order.playerKills')} value={number(detail.playerKills)} />
            {/* el juego lo guarda en decimas de punto de vida, y un corazon son dos puntos */}
            <Tile label={t('stats.damageDealt')} value={number(counter('damage_dealt') / 20)} />
            <Tile label={t('stats.damageTaken')} value={number(counter('damage_taken') / 20)} />
            <Tile label={t('stats.distance')} value={distance(trips.reduce((sum, trip) => sum + trip.cm, 0))} />
          </div>
          <div className="stats-groups">
            {groups.map((group) => (
              <Group key={group} title={t(`stats.group.${group}`)} rows={(detail.top[group] ?? []).map((item) => [item.id, item.name, number(item.count)])} />
            ))}
            <Group title={t('stats.group.travel')} rows={trips.slice(0, 5).map((trip) => [trip.key, t(`stats.travel.${trip.key}`), distance(trip.cm)])} />
            <Group title={t('stats.group.daily')} rows={habits.map(([name, key]) => [name, t(`stats.daily.${name}`), number(counter(key))])} />
          </div>
        </>
      )}
    </Modal>
  )
}

function Tile({ label, value }: { label: string; value: string }) {
  return (
    <div className="slot">
      <span className="muted small">{label}</span>
      <span>{value}</span>
    </div>
  )
}

// Group es una lista corta. rows lleva clave, nombre y valor; sin filas no se ve
function Group({ title, rows }: { title: string; rows: [string, string, string][] }) {
  if (rows.length === 0) return null
  return (
    <section>
      <h3>{title}</h3>
      {rows.map(([key, label, value]) => (
        <div key={key} className="kv">
          <span className="muted">{label}</span>
          <span>{value}</span>
        </div>
      ))}
    </section>
  )
}
