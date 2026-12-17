import { catalogError } from '../../lib/api'

export function CatalogError({ error, retry }: { error: unknown; retry?: () => void }) {
  return <div className="state">
    <p role="alert">{catalogError(error)}</p>
    {retry && <button type="button" className="button secondary" onClick={retry}>Try again</button>}
  </div>
}

export function CatalogLoading() {
  return <p className="state" role="status">Loading the menu…</p>
}
