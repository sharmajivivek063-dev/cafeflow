import { useEffect, useRef } from 'react'
import { Link, NavLink, Route, Routes, useLocation } from 'react-router-dom'
import { Home } from '../pages/Home'
import { Menu } from '../pages/Menu'
import { ProductDetail } from '../pages/ProductDetail'

function NavigationFocus({ main }: { main: React.RefObject<HTMLElement | null> }) {
  const { pathname, hash } = useLocation()
  const previous = useRef('')
  useEffect(() => {
    const location = pathname + hash
    if (previous.current === location) return
    const initial = previous.current === ''
    previous.current = location
    const target = hash ? document.getElementById(hash.slice(1)) : null
    if (target) {
      target.focus({ preventScroll: true })
      target.scrollIntoView()
    } else if (!initial) {
      main.current?.focus({ preventScroll: true })
      window.scrollTo(0, 0)
    }
  }, [pathname, hash, main])
  return null
}

export function App() {
  const main = useRef<HTMLElement>(null)
  return <>
    <a className="skip-link" href="#main">Skip to content</a>
    <header className="site-header">
      <div className="shell header-inner">
        <Link to="/" className="wordmark" aria-label="CafeFlow home">
          <span className="brand-icon" aria-hidden="true">✦</span>CafeFlow<span className="wordmark-dot">.</span>
        </Link>
        <nav aria-label="Main navigation">
          <NavLink end to="/">Home</NavLink>
          <Link to="/#story">Our story</Link>
          <Link to="/#visit">Visit</Link>
        </nav>
        <NavLink className="button button-small" to="/menu">View menu <span aria-hidden="true">↗</span></NavLink>
      </div>
    </header>
    {import.meta.env.MODE === 'mock' && <p className="demo-notice">Demo mode · Sample menu and prices</p>}
    <main id="main" ref={main} tabIndex={-1}>
      <NavigationFocus main={main} />
      <Routes>
        <Route path="/" element={<Home />} />
        <Route path="/menu" element={<Menu />} />
        <Route path="/menu/:productId" element={<ProductDetail />} />
        <Route path="*" element={<div className="shell page"><h1>Page not found</h1><Link to="/">Return home</Link></div>} />
      </Routes>
    </main>
    <footer className="site-footer">
      <div className="shell footer-inner">
        <Link to="/" className="wordmark">CafeFlow<span className="wordmark-dot">.</span></Link>
        <span>Indian café · Pickup only</span>
        <Link to="/#visit">Visit information <span aria-hidden="true">↗</span></Link>
      </div>
    </footer>
  </>
}
