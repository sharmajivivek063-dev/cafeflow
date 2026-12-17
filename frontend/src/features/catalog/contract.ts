import { z } from 'zod'

// Public catalog schemas mirror docs/openapi.yaml. Product summaries omit options.
const id = z.number().int().positive()
const paise = z.number().int().min(0).max(1_000_000_000)

export const categorySchema = z.object({
  id, name: z.string(), sort_order: z.number().int().min(0), is_active: z.boolean(),
})

const valueSchema = z.object({ id, name: z.string(), price_delta_paise: paise })
const optionSchema = z.object({
  id,
  name: z.string(),
  min_select: z.number().int().min(0),
  max_select: z.number().int().min(1),
  values: z.array(valueSchema),
}).refine((option) => option.min_select <= option.max_select && option.max_select <= option.values.length)

export const productSchema = z.object({
  id,
  category_id: id,
  name: z.string(),
  description: z.string(),
  base_price_paise: paise,
  is_available: z.boolean(),
  options: z.array(optionSchema).optional(),
})

export type Category = z.infer<typeof categorySchema>
export type Product = z.infer<typeof productSchema>
export type Option = z.infer<typeof optionSchema>

const wholeRupees = new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR', maximumFractionDigits: 0 })
const fractionalRupees = new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR' })
export const formatPrice = (amountPaise: number) => (
  (amountPaise % 100 === 0 ? wholeRupees : fractionalRupees).format(amountPaise / 100)
)
