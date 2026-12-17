import { Link } from 'react-router-dom'
import { formatPrice, type Product } from './contract'

export function ProductCard({ product, category }: { product: Product; category?: string }) {
  return <article className="product-card">
    {category && <p className="card-category">{category}</p>}
    <h3><Link to={`/menu/${product.id}`}>{product.name}</Link></h3>
    <p>{product.description}</p>
    <div className="card-bottom">
      <strong>{formatPrice(product.base_price_paise)}</strong>
      <span aria-hidden="true">↗</span>
    </div>
  </article>
}
