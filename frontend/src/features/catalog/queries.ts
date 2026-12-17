import { infiniteQueryOptions, queryOptions } from '@tanstack/react-query'
import { z } from 'zod'
import { getJson } from '../../lib/api'
import { categorySchema, productSchema } from './contract'

export const pageSize = 24
const maxOffset = 10_000

export const categoriesQuery = infiniteQueryOptions({
  queryKey: ['catalog', 'categories'],
  initialPageParam: 0,
  queryFn: ({ signal, pageParam }) => getJson(
    `/menu/categories?limit=${pageSize}&offset=${pageParam}`,
    z.object({ items: z.array(categorySchema) }), signal,
  ),
  getNextPageParam: (last, _pages, offset) => (
    last.items.length === pageSize && offset + pageSize <= maxOffset ? offset + pageSize : undefined
  ),
})

export const productsQuery = (category: number) => infiniteQueryOptions({
  queryKey: ['catalog', 'products', category],
  initialPageParam: 0,
  queryFn: ({ signal, pageParam }) => getJson(
    `/menu/products?limit=${pageSize}&offset=${pageParam}&category_id=${category}`,
    z.object({ items: z.array(productSchema) }), signal,
  ),
  getNextPageParam: (last, _pages, offset) => (
    last.items.length === pageSize && offset + pageSize <= maxOffset ? offset + pageSize : undefined
  ),
})

export const productQuery = (id: number) => queryOptions({
  queryKey: ['catalog', 'product', id],
  queryFn: ({ signal }) => getJson(`/menu/products/${id}`, productSchema, signal),
})
