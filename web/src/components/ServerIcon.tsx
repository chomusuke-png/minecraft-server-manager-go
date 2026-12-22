import { api, type Instance } from '../api'

// ServerIcon es el icono que ven los jugadores en su lista de servidores. sin
// uno propio va el de la aplicacion apagado, para que las tarjetas no salten
export function ServerIcon({ instance, size }: { instance: Instance; size: number }) {
  const src = instance.icon ? api.iconURL(instance.name, instance.icon) : '/icon.png'
  return <img className="server-icon" data-empty={!instance.icon} src={src} alt="" width={size} height={size} />
}
