import type { Integration } from '../types'
import { BlueMapTab } from './BlueMapTab'
import { BlueMapWindow } from './BlueMapWindow'

export const bluemap: Integration = { Window: BlueMapWindow, Tab: BlueMapTab }
