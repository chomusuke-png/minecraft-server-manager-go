// en Minecraft 1.21.11 les cambiaron el nombre a todas. Aca van las que no salen
// de separar las palabras del nombre viejo; los textos usan el nuevo
const renamed: Record<string, string> = {
  announceAdvancements: 'show_advancement_messages',
  commandBlocksEnabled: 'command_blocks_work',
  commandModificationBlockLimit: 'max_block_modifications',
  disableElytraMovementCheck: 'disable_elytra_movement_check',
  doDaylightCycle: 'advance_time',
  doEntityDrops: 'entity_drops',
  doImmediateRespawn: 'immediate_respawn',
  doInsomnia: 'spawn_phantoms',
  doLimitedCrafting: 'limited_crafting',
  doMobLoot: 'mob_drops',
  doMobSpawning: 'spawn_mobs',
  doPatrolSpawning: 'spawn_patrols',
  doTileDrops: 'block_drops',
  doTraderSpawning: 'spawn_wandering_traders',
  doVinesSpread: 'spread_vines',
  doWardenSpawning: 'spawn_wardens',
  doWeatherCycle: 'advance_weather',
  maxCommandChainLength: 'max_command_sequence_length',
  maxCommandForkCount: 'max_command_forks',
  minecartMaxSpeed: 'max_minecart_speed',
  naturalRegeneration: 'natural_health_regeneration',
  snowAccumulationHeight: 'max_snow_accumulation_height',
  spawnerBlocksEnabled: 'spawner_blocks_work',
  spawnRadius: 'respawn_radius',
}

const common = ['keep_inventory', 'advance_time', 'advance_weather', 'mob_griefing', 'do_fire_tick', 'fire_spread_radius_around_player']

export function shortName(name: string): string {
  return name.replace(/^minecraft:/, '')
}

export function ruleId(name: string): string {
  const short = shortName(name)
  return renamed[short] ?? short.replace(/[A-Z]/g, (letter) => `_${letter.toLowerCase()}`)
}

export function commonOrder(name: string): number {
  return common.indexOf(ruleId(name))
}
