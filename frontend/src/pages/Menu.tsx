import { useInfiniteQuery } from '@tanstack/react-query'
import { useSearchParams } from 'react-router-dom'
import { CatalogError, CatalogLoading } from '../features/catalog/CatalogState'
import { ProductCard } from '../features/catalog/ProductCard'
import { categoriesQuery, productsQuery } from '../features/catalog/queries'

export function Menu() {
  const [params, setParams] = useSearchParams()
  const query = (params.get('q') ?? '').slice(0, 100)
  const rawCategory = Number(params.get('category') ?? 0)
  const category = Number.isSafeInteger(rawCategory) && rawCategory > 0 ? rawCategory : 0
  const categories = useInfiniteQuery(categoriesQuery)
  const products = useInfiniteQuery(productsQuery(category))
  const allCategories = categories.data?.pages.flatMap((page) => page.items) ?? []
  const items = products.data?.pages.flatMap((page) => page.items) ?? []
  const needle = query.trim().toLocaleLowerCase('en-IN')
  const visible = items.filter(({ name, description }) => `${name} ${description}`.toLocaleLowerCase('en-IN').includes(needle))

  function update(key: string, value: string, replace = false) {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    setParams(next, { replace })
  }

  return <div className="shell page menu-page">
    <p className="eyebrow">Pickup menu</p>
    <h1>The menu.</h1>
    <p className="page-intro">Coffee and café bites. Listed prices are estimates.</p>
    <label className="search">
      <span>Search menu</span>
      <input type="search" value={query} onChange={(event) => update('q', event.target.value, true)} placeholder="Try filter coffee" maxLength={100} />
    </label>
    <div className="filters" role="group" aria-label="Categories">
      <button type="button" aria-pressed={category === 0} onClick={() => update('category', '')}>All items</button>
      {allCategories.map((item) => <button key={item.id} type="button" aria-pressed={category === item.id} onClick={() => update('category', String(item.id))}>{item.name}</button>)}
      {categories.hasNextPage && <button type="button" disabled={categories.isFetchingNextPage} onClick={() => void categories.fetchNextPage()}>More categories</button>}
    </div>
    {categories.isError && <CatalogError error={categories.error} retry={() => void (categories.isFetchNextPageError ? categories.fetchNextPage() : categories.refetch())} />}
    {products.isPending && <CatalogLoading />}
    {products.isError && !products.data && <CatalogError error={products.error} retry={() => void products.refetch()} />}
    {products.data && <>
      <p className="results" role="status">{visible.length} {visible.length === 1 ? 'item' : 'items'} shown{needle && products.hasNextPage ? ' · searching loaded items' : ''}</p>
      {visible.length > 0
        ? <div className="product-grid">{visible.map((item) => <ProductCard key={item.id} product={item} category={allCategories.find((c) => c.id === item.category_id)?.name} />)}</div>
        : <div className="state"><p>{needle ? 'No matching items.' : 'No items are available in this menu.'}</p>{needle && <button className="button secondary" onClick={() => update('q', '')}>Clear search</button>}</div>}
      {products.isFetchNextPageError && <CatalogError error={products.error} />}
      {products.hasNextPage && <button type="button" className="button secondary load-more" disabled={products.isFetchingNextPage} onClick={() => void products.fetchNextPage()}>
        {products.isFetchingNextPage ? 'Loading…' : products.isFetchNextPageError ? 'Retry loading more items' : 'Load more items'}
      </button>}
    </>}
  </div>
}
