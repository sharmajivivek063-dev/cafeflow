import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router-dom'
import { CatalogError, CatalogLoading } from '../features/catalog/CatalogState'
import { productQuery } from '../features/catalog/queries'
import { formatPrice, type Option, type Product } from '../features/catalog/contract'
import { ApiError } from '../lib/api'

export function ProductDetail() {
  const { productId } = useParams()
  const id = Number(productId)
  const valid = /^\d+$/.test(productId ?? '') && Number.isSafeInteger(id) && id > 0
  const product = useQuery({ ...productQuery(id), enabled: valid })
  return <article className="shell page detail-page">
    <Link className="text-link" to="/menu"><span aria-hidden="true">←</span> Back to menu</Link>
    {!valid ? <h1>Menu item not found</h1>
      : product.isPending ? <CatalogLoading />
      : product.isError ? <CatalogError error={product.error} retry={product.error instanceof ApiError && product.error.status === 404 ? undefined : () => void product.refetch()} />
      : <OptionsPreview key={product.data.id} product={product.data} />}
  </article>
}

function OptionsPreview({ product }: { product: Product }) {
  const [selected, setSelected] = useState<Record<number, number[]>>({})
  const options = product.options ?? []
  const estimate = options.reduce((cost, group) => cost + group.values.reduce(
    (sum, value) => sum + (selected[group.id]?.includes(value.id) ? value.price_delta_paise : 0), 0,
  ), product.base_price_paise)
  const missing = options.some((group) => group.values.filter((value) => selected[group.id]?.includes(value.id)).length < group.min_select)

  function toggle(group: Option, id: number) {
    setSelected((previous) => {
      const choices = previous[group.id] ?? []
      if (choices.includes(id)) return { ...previous, [group.id]: choices.filter((choice) => choice !== id) }
      if (group.max_select === 1) return { ...previous, [group.id]: [id] }
      if (choices.length < group.max_select) return { ...previous, [group.id]: [...choices, id] }
      return previous
    })
  }

  return <>
    <h1>{product.name}</h1>
    <p className="page-intro">{product.description}</p>
    {options.length > 0 && <h2>Explore your options</h2>}
    <div className="option-groups">{options.map((group) => {
      const choices = selected[group.id] ?? []
      return <fieldset className="option-group" key={group.id} aria-describedby={`rule-${group.id}`}>
        <legend>{group.name}</legend>
        <p id={`rule-${group.id}`}>{group.min_select === group.max_select
          ? `Choose ${group.max_select}`
          : group.min_select === 0 ? `Optional · Choose up to ${group.max_select}`
          : `Choose ${group.min_select} to ${group.max_select}`}</p>
        {group.values.map((value) => {
          const checked = choices.includes(value.id)
          const radio = group.min_select === 1 && group.max_select === 1
          return <label key={value.id} className="option-value">
            <input type={radio ? 'radio' : 'checkbox'} name={`option-${group.id}`} checked={checked}
              disabled={group.max_select > 1 && !checked && choices.length >= group.max_select}
              onChange={() => toggle(group, value.id)} />
            <span>{value.name}</span>
            <span>{value.price_delta_paise ? `+ ${formatPrice(value.price_delta_paise)}` : 'Included'}</span>
          </label>
        })}
      </fieldset>
    })}</div>
    <p className="estimate" role="status"><strong>Estimated price {formatPrice(estimate)}</strong>{missing && <span>Choose the required options for a complete estimate.</span>}</p>
  </>
}
