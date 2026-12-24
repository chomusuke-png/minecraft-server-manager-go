import { bluemap } from './bluemap'
import { chunky } from './chunky'
import { luckperms } from './luckperms'
import { spark } from './spark'
import type { Integration } from './types'

export const integrations: Record<string, Integration | undefined> = { chunky, luckperms, spark, bluemap }
