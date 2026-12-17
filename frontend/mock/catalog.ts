import type { Plugin } from 'vite'
import type { Category, Product } from '../src/features/catalog/contract'

const categories: Category[] = [
  { id: 1, name: 'Hot coffee', sort_order: 10, is_active: true },
  { id: 2, name: 'Cold coffee', sort_order: 20, is_active: true },
  { id: 3, name: 'Café bites', sort_order: 30, is_active: true },
]
const products: Product[] = [
  {
    id: 1, category_id: 1, name: 'South Indian Filter Coffee', description: 'A mellow, strong decoction with hot milk and a frothy finish.', base_price_paise: 6500, is_available: true,
    options: [
      { id: 1, name: 'Size', min_select: 1, max_select: 1, values: [
        { id: 11, name: 'Regular', price_delta_paise: 0 }, { id: 12, name: 'Large', price_delta_paise: 2000 },
      ] },
      { id: 2, name: 'Add-ons', min_select: 0, max_select: 1, values: [
        { id: 21, name: 'Extra decoction', price_delta_paise: 1500 },
      ] },
    ],
  },
  { id: 2, category_id: 2, name: 'Iced Coffee', description: 'Cold coffee over ice with a smooth, milky finish.', base_price_paise: 9500, is_available: true },
  { id: 3, category_id: 3, name: 'Masala Toast', description: 'A toasted sandwich with spiced potato and chutney.', base_price_paise: 7900, is_available: true },
]

function paginate<T>(items: T[], params: URLSearchParams) {
  const offset = Number(params.get('offset') ?? 0)
  const limit = Number(params.get('limit') ?? 20)
  return { items: items.slice(offset, offset + limit) }
}

export function mockCatalog(): Plugin {
  return {
    name: 'cafeflow-demo-catalog',
    configureServer(server) {
      server.middlewares.use('/api/v1', (req, res, next) => {
        if (req.method !== 'GET') return next()
        const url = new URL(req.url ?? '/', 'http://localhost')
        let body: unknown
        if (url.pathname === '/menu/categories') body = paginate(categories, url.searchParams)
        else if (url.pathname === '/menu/products') {
          const category = Number(url.searchParams.get('category_id') ?? 0)
          const matches = products.filter((product) => !category || product.category_id === category)
          body = paginate(matches.map(({ id, category_id, name, description, base_price_paise, is_available }) => (
            { id, category_id, name, description, base_price_paise, is_available }
          )), url.searchParams)
        } else if (/^\/menu\/products\/\d+$/.test(url.pathname)) {
          body = products.find(({ id }) => url.pathname === `/menu/products/${id}`)
          if (!body) {
            res.statusCode = 404
            body = { error: 'not_found', request_id: 'demo' }
          }
        } else return next()
        res.setHeader('Content-Type', 'application/json')
        res.end(JSON.stringify(body))
      })
    },
  }
}
