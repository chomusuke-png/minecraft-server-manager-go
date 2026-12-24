import { bluemap } from './bluemap'
import { chunky } from './chunky'
import { luckperms } from './luckperms'
import { spark } from './spark'
import type { Integration } from './types'

// integrations son las que conoce el panel, por el ID que les da el servidor.
// para sumar una basta con agregarla aca: lo demas va en su carpeta
export const integrations: Record<string, Integration | undefined> = { chunky, luckperms, spark, bluemap }
