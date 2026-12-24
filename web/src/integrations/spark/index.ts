import type { Integration } from '../types'
import { SparkWindow } from './SparkWindow'

export const spark: Integration = {
  Window: SparkWindow,
  notice: ({ instance }, t) => ({ title: t('spark.notice.title', { name: instance }), text: t('spark.notice.text') }),
}
