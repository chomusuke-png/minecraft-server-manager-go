import { bluemap } from './bluemap'
import { chunky } from './chunky'
import { luckperms } from './luckperms'
import { plasmovoice } from './plasmovoice'
import { spark } from './spark'
import type { Integration } from './types'
import { voicechat } from './voicechat'

export const integrations: Record<string, Integration | undefined> = { chunky, luckperms, spark, bluemap, voicechat, plasmovoice }
