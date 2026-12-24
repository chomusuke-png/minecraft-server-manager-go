import { useState } from 'react'
import { api, type Instance } from '../api'
import { PlayerAvatar } from './ui'

export function PlayerHead({ instance, name }: { instance: Instance; name: string }) {
  const [failed, setFailed] = useState(false)
  return (
    <span className="player-head">
      <PlayerAvatar name={name || '?'} size={28} />
      {name && !failed && <img src={api.playerHeadURL(instance.name, name)} alt="" loading="lazy" onError={() => setFailed(true)} />}
    </span>
  )
}
