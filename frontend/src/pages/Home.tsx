import { useInfiniteQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { ProductCard } from '../features/catalog/ProductCard'
import { CatalogError, CatalogLoading } from '../features/catalog/CatalogState'
import { productsQuery } from '../features/catalog/queries'

const gallery = [
  { file: 'filter', alt: 'Filter coffee served in a steel tumbler and saucer' },
  { file: 'iced', alt: 'Iced coffee in a ribbed glass with ice' },
  { file: 'toast', alt: 'Toasted masala sandwiches on parchment' },
]

export function Home() {
  const menu = useInfiniteQuery(productsQuery(0))
  const picks = menu.data?.pages[0]?.items.slice(0, 3) ?? []
  return <>
    <section className="hero shell" aria-labelledby="home-heading">
      <div className="hero-content">
        <p className="eyebrow"><span aria-hidden="true">✦</span> The everyday Indian café</p>
        <h1 id="home-heading">Good coffee.<br /><em>Easy days.</em></h1>
        <p className="hero-description">South Indian filter coffee, chilled favourites, and something to snack on. Simple café comforts for pickup.</p>
        <div className="hero-actions">
          <Link className="button" to="/menu">Explore the menu <span aria-hidden="true">↗</span></Link>
          <Link className="text-link" to="/#story">Our story <span aria-hidden="true">↓</span></Link>
        </div>
      </div>
      <figure className="hero-photo">
        <img src="/images/coffee-pour.webp" alt="A stream of South Indian filter coffee pouring into a steel tumbler" width="1440" height="960" fetchPriority="high" />
      </figure>
    </section>
    <section className="menu-preview" aria-labelledby="preview-heading">
      <div className="shell">
        <div className="section-heading">
          <div><p className="eyebrow">On the menu</p><h2 id="preview-heading">Find your usual.</h2><p className="results">Listed prices are estimates.</p></div>
          <Link className="text-link" to="/menu">Browse full menu <span aria-hidden="true">↗</span></Link>
        </div>
        {menu.isPending && <CatalogLoading />}
        {menu.isError && !menu.data && <CatalogError error={menu.error} retry={() => void menu.refetch()} />}
        {!menu.isPending && !menu.isError && picks.length === 0 && <p className="state">Menu items will appear here when the café adds them.</p>}
        {picks.length > 0 && <div className="product-grid">{picks.map((product) => <ProductCard key={product.id} product={product} />)}</div>}
      </div>
    </section>
    <section id="story" tabIndex={-1} className="shell story" aria-labelledby="story-heading">
      <div>
        <p className="eyebrow">Our story</p>
        <h2 id="story-heading">A small café for the everyday.</h2>
        <p>CafeFlow starts with a familiar idea. A good cup of filter coffee and a quick bite should fit into an ordinary day. The café is built around a short, affordable menu and simple pickup.</p>
      </div>
      <figure>
        <div className="gallery">
          {gallery.map(({ file, alt }) => <img key={file} src={`/images/${file}.webp`} alt={alt} width="768" height="512" loading="lazy" />)}
        </div>
        <figcaption>Illustrative coffee and café photography.</figcaption>
      </figure>
    </section>
    <section id="visit" tabIndex={-1} className="visit" aria-labelledby="visit-heading">
      <div className="shell">
        <p className="eyebrow">Plan a visit</p>
        <h2 id="visit-heading">See you at the counter.</h2>
        <dl className="visit-details">
          <div><dt>Opening hours</dt><dd>Hours will be published before opening.</dd></div>
          <div><dt>Location</dt><dd>The pickup address is yet to be confirmed.</dd></div>
          <div><dt>Contact</dt><dd>Contact details will be available before opening.</dd></div>
        </dl>
      </div>
    </section>
  </>
}
