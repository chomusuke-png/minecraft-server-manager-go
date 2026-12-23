import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { type NoticeKind, noticeKinds, noticeOn, setNoticeOn } from '../notices'
import { useSession } from '../session'

// NoticeSettings elige que avisos salen en la esquina de este navegador
export function NoticeSettings() {
  const { t } = useTranslation()
  const { admin } = useSession()
  // el del disco es solo para quien puede hacer algo
  const kinds = noticeKinds.filter((kind) => admin || kind !== 'disk')
  const [on, setOn] = useState<NoticeKind[]>(() => kinds.filter(noticeOn))

  function toggle(kind: NoticeKind, value: boolean) {
    setNoticeOn(kind, value)
    setOn(kinds.filter(noticeOn))
  }

  return (
    <section className="panel">
      <div className="grass-edge" />
      <div className="section">
        <h2>{t('notices.title')}</h2>
        <p className="muted" style={{ margin: 0 }}>
          {t('notices.intro')}
        </p>
        <div className="grid-2 grid-free" style={{ rowGap: 0 }}>
          {kinds.map((kind) => (
            <label key={kind} className="check">
              <input type="checkbox" checked={on.includes(kind)} onChange={(event) => toggle(kind, event.target.checked)} />
              {t(`notices.kind.${kind}`)}
            </label>
          ))}
        </div>
      </div>
    </section>
  )
}
