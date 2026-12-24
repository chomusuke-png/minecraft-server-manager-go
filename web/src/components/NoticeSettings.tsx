import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { noticeKinds, noticeOn, setNoticeOn } from '../notices'
import { useSession } from '../session'

export function NoticeSettings() {
  const { t } = useTranslation()
  const { admin } = useSession()
  const kinds = noticeKinds.filter(({ kind }) => admin || !['disk', 'update'].includes(kind))
  const read = () => kinds.map(({ kind }) => kind).filter(noticeOn)
  const [on, setOn] = useState<string[]>(read)

  function toggle(kind: string, value: boolean) {
    setNoticeOn(kind, value)
    setOn(read())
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
          {kinds.map(({ kind, label }) => (
            <label key={kind} className="check">
              <input type="checkbox" checked={on.includes(kind)} onChange={(event) => toggle(kind, event.target.checked)} />
              {t(label)}
            </label>
          ))}
        </div>
      </div>
    </section>
  )
}
