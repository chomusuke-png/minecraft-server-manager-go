import { api, type Instance } from '../api'

// ServerIcon es el icono que ven los jugadores en su lista de servidores
export function ServerIcon({ instance, size }: { instance: Instance; size: number }) {
  return <IconImage src={instance.icon && api.iconURL(instance.name, instance.icon)} size={size} />
}

// IconImage muestra un icono. si no hay va el de la aplicacion apagado, para que
// las tarjetas no salten
export function IconImage({ src, size }: { src?: string; size: number }) {
  return <img className="server-icon" data-empty={!src} src={src || '/icon.png'} alt="" width={size} height={size} />
}
