import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, expect, test, vi } from 'vitest'
import { Menu } from '../../pages/Menu'
import { ProductDetail } from '../../pages/ProductDetail'

const coffee = { id: 1, category_id: 1, name: 'Filter Coffee', description: 'Dark roast', base_price_paise: 6500, is_available: true }
const toast = { id: 2, category_id: 2, name: 'Masala Toast', description: 'Potato sandwich', base_price_paise: 7900, is_available: true }

function renderCatalog(path: string) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(<QueryClientProvider client={client}>
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/menu" element={<Menu />} />
        <Route path="/menu/:productId" element={<ProductDetail />} />
      </Routes>
    </MemoryRouter>
  </QueryClientProvider>)
}

afterEach(() => vi.unstubAllGlobals())

test('searches the loaded list and requests the chosen category from the API', async () => {
  const fetcher = vi.fn(async (input: string) => {
    const url = new URL(input)
    if (url.pathname.endsWith('categories')) {
      return Response.json({ items: [{ id: 2, name: 'Bites', sort_order: 10, is_active: true }] })
    }
    return Response.json({ items: url.searchParams.get('category_id') === '2' ? [toast] : [coffee, toast] })
  })
  vi.stubGlobal('fetch', fetcher)
  renderCatalog('/menu')
  const user = userEvent.setup()
  expect(await screen.findByRole('link', { name: 'Filter Coffee' })).toBeVisible()
  await user.type(screen.getByRole('searchbox'), 'masala')
  expect(screen.queryByRole('link', { name: 'Filter Coffee' })).not.toBeInTheDocument()
  expect(screen.getByRole('link', { name: 'Masala Toast' })).toBeVisible()
  await user.click(screen.getByRole('button', { name: 'Bites' }))
  expect(await screen.findByRole('link', { name: 'Masala Toast' })).toBeVisible()
  expect(fetcher.mock.calls.some(([url]) => url.includes('category_id=2'))).toBe(true)
})

test('shows loading and recovers from a failed menu request', async () => {
  let requests = 0
  vi.stubGlobal('fetch', vi.fn(async (input: string) => {
    if (input.includes('/categories')) return Response.json({ items: [] })
    requests++
    return requests === 1 ? new Response(null, { status: 500 }) : Response.json({ items: [] })
  }))
  renderCatalog('/menu')
  expect(screen.getByRole('status')).toHaveTextContent('Loading')
  expect(await screen.findByRole('alert')).toHaveTextContent('try again')
  await userEvent.click(screen.getByRole('button', { name: 'Try again' }))
  expect(await screen.findByText('No items are available in this menu.')).toBeVisible()
})

test('previews required options and applies their paise amount to the estimate', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => Response.json({
    ...coffee,
    options: [{
      id: 1, name: 'Size', min_select: 1, max_select: 1, values: [
        { id: 1, name: 'Regular', price_delta_paise: 0 },
        { id: 2, name: 'Large', price_delta_paise: 1250 },
      ],
    }],
  })))
  renderCatalog('/menu/1')
  expect(await screen.findByRole('heading', { name: 'Filter Coffee' })).toBeVisible()
  expect(screen.getByRole('status')).toHaveTextContent('Choose the required options')
  await userEvent.click(screen.getByRole('radio', { name: /Large/ }))
  expect(screen.getByRole('status')).toHaveTextContent('Estimated price ₹77.50')
  expect(screen.getByRole('status')).not.toHaveTextContent('Choose the required options')
})

test('shows the unavailable message for missing products', async () => {
  vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 404 })))
  renderCatalog('/menu/99')
  expect(await screen.findByRole('alert')).toHaveTextContent('no longer available')
})
