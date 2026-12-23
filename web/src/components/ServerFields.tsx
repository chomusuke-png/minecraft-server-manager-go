import { useTranslation } from 'react-i18next'
import { LoaderIcon } from './LoaderIcon'
import type { ServerChoiceState } from './useServerChoice'

// ServerFields son los campos para elegir el servidor. con cards el tipo se
// elige con tarjetas, como en el asistente; sin cards, con una lista
export function ServerFields({ state, cards = false }: { state: ServerChoiceState; cards?: boolean }) {
  const { t } = useTranslation()
  const { loaders, loader, setLoader, mcList, mcVersion, setMcVersion, bases, base, setBase, versions, loaderVersion, setLoaderVersion, loadingVersions, unsupportedMc } = state

  const range = mcList && mcList.stable.length > 0 ? t('install.mcVersionRange', { oldest: mcList.stable[mcList.stable.length - 1], newest: mcList.stable[0] }) : ''
  const otherVersions = (versions?.known ?? []).filter((v) => v !== versions?.default && v !== versions?.latest).slice(0, 40)

  return (
    <>
      {cards && (
        <div className="loader-cards" role="radiogroup" aria-label={t('install.loader')}>
          {loaders.map((item) => (
            <button
              key={item.type}
              type="button"
              role="radio"
              aria-checked={loader === item.type}
              className="slot loader-card"
              onClick={() => setLoader(item.type)}
            >
              <LoaderIcon type={item.type} />
              <span className="shadow">{item.label}</span>
              <span className="muted small">{t(`install.supports.${item.supports}`)}</span>
            </button>
          ))}
        </div>
      )}

      <div className="grid-2">
        {!cards && (
          <div className="form-row">
            <label htmlFor="loader">{t('install.loader')}</label>
            <select id="loader" className="field" value={loader} onChange={(e) => setLoader(e.target.value)}>
              {loaders.map((item) => (
                <option key={item.type} value={item.type}>
                  {item.label} — {t(`install.supports.${item.supports}`)}
                </option>
              ))}
            </select>
          </div>
        )}

        <div className="form-row">
          <label htmlFor="mc-version">
            {t('install.mcVersion')} {range && <span className="small">({range})</span>}
          </label>
          <input
            id="mc-version"
            className="field"
            list="mc-versions"
            value={mcVersion}
            placeholder={mcList?.stable[0] ?? ''}
            onChange={(e) => setMcVersion(e.target.value)}
            aria-describedby="mc-version-hint"
          />
          <datalist id="mc-versions">
            {mcList?.stable.slice(0, 80).map((version) => <option key={version} value={version} />)}
          </datalist>
          <span id="mc-version-hint" className="muted small">
            {t('install.mcVersionHint')}
          </span>
          {unsupportedMc && (
            <span className="small" role="status" style={{ color: 'var(--gold)' }}>
              {t('install.mcVersionUnsupported', { loader: loaders.find((item) => item.type === loader)?.label ?? loader, version: mcVersion.trim() })}
            </span>
          )}
        </div>

        {loader === 'arclight' && bases.length > 0 && (
          <div className="form-row">
            <label htmlFor="base">{t('install.base')}</label>
            <select id="base" className="field" value={base} onChange={(e) => setBase(e.target.value)}>
              {bases.map((item) => (
                <option key={item.base} value={item.base}>
                  {item.label}
                </option>
              ))}
            </select>
          </div>
        )}

        {loader !== 'vanilla' && (
          <div className="form-row">
            <label htmlFor="loader-version">{t('install.loaderVersion')}</label>
            <select id="loader-version" className="field" value={loaderVersion} onChange={(e) => setLoaderVersion(e.target.value)} disabled={!versions}>
              {!versions && <option value="">{loadingVersions ? t('install.loadingVersions') : '—'}</option>}
              {versions && <option value="">{t('install.loaderVersionDefault', { version: versions.default })}</option>}
              {versions?.latest && versions.latest !== versions.default && (
                <option value={versions.latest}>{t('install.loaderVersionLatest', { version: versions.latest })}</option>
              )}
              {otherVersions.map((version) => (
                <option key={version} value={version}>
                  {version}
                </option>
              ))}
            </select>
          </div>
        )}
      </div>
    </>
  )
}
