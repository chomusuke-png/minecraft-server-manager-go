import { useTranslation } from 'react-i18next'
import type { IntegrationWindowProps } from '../types'
import { NumberField, Toggle, VoiceWindow } from '../voice/VoiceWindow'

interface Settings {
  distance: number
  whisper: number
  groups: boolean
  recording: boolean
  required: boolean
}

export function VoiceChatWindow({ instance, onClose }: IntegrationWindowProps) {
  const { t } = useTranslation()
  return (
    <VoiceWindow<Settings>
      id="voicechat"
      instance={instance}
      onClose={onClose}
      fields={(settings, change) => (
        <>
          <div className="grid-2">
            <NumberField id="voice-distance" label={t('voicechat.distance')} hint={t('voicechat.distanceHint')} value={settings.distance} onChange={(distance) => change({ distance })} />
            <NumberField id="voice-whisper" label={t('voicechat.whisper')} hint={t('voicechat.whisperHint')} value={settings.whisper} max={settings.distance} onChange={(whisper) => change({ whisper })} />
          </div>
          <div>
            <Toggle label={t('voicechat.groups')} checked={settings.groups} onChange={(groups) => change({ groups })} />
            <Toggle label={t('voicechat.recording')} checked={settings.recording} onChange={(recording) => change({ recording })} />
            <Toggle label={t('voice.required')} checked={settings.required} onChange={(required) => change({ required })} />
          </div>
        </>
      )}
    />
  )
}
