// Canonical Studio review navigation, shared by Studio and Cockpit. It requires
// no login, API client or framework in the host and never loads a remote script.
export function reviewLinks(repository, base = 'HEAD', head = 'WORKTREE', path = '') {
  const segments = repository?.split('/')
  if (segments?.length !== 3 || segments[0] !== 'github.com' ||
    segments.slice(1).some(part => !/^(?!\.{1,2}$)[A-Za-z0-9._-]+$/.test(part))) return null
  const files = path ? path.split('/') : []
  if (files.some(part => !part || ['.', '..'].includes(part) || part.includes('\\') ||
    Array.from(part).some(character => character.codePointAt(0) < 32))) return null
  const studio = new URL('/app/' + [...segments, ...files].map(encodeURIComponent).join('/'), 'https://specscore.studio')
  // Only resolvable forge refs belong in Studio's README/content request.
  if (!['HEAD','WORKTREE'].includes(head)) studio.searchParams.set('ref', head)
  const fragment = new URLSearchParams({page: 'comparison', base, head})
  studio.hash = fragment.toString()
  const graph = new URL('https://codegrapher.dev/compare/')
  graph.search = new URLSearchParams({repository, base, head}).toString()
  return {studio: studio.href, graph: graph.href}
}

export class StudioReviewLinks extends HTMLElement {
  static observedAttributes = ['repository','base-ref','head-ref','artifact-path','current']
  constructor() { super(); this.attachShadow({mode:'open'}) }
  connectedCallback() { this.render() }
  attributeChangedCallback() { this.render() }
  render() {
    this.shadowRoot.replaceChildren()
    const base = this.getAttribute('base-ref') || 'HEAD'
    const head = this.getAttribute('head-ref') || 'WORKTREE'
    const urls = reviewLinks(this.getAttribute('repository'), base, head, this.getAttribute('artifact-path') || '')
    if (!urls) return
    const style = document.createElement('style')
    style.textContent = ':host{display:block;color:inherit}nav{display:flex;flex-wrap:wrap;gap:.45rem 1rem;margin:.5rem 0 1rem}a{color:inherit;text-underline-offset:.2em;font:600 .94rem/1.5 system-ui}a:focus-visible{outline:2px solid currentColor;outline-offset:3px}'
    const nav = document.createElement('nav')
    nav.setAttribute('aria-label','Repository review tools')
    for (const [key,label] of [['studio','Open specification in SpecScore Studio'],['graph','Compare revisions in CodeGrapher']]) {
      if (this.getAttribute('current') === key) continue
      const link = document.createElement('a')
      link.href = urls[key]
      link.textContent = label
      link.referrerPolicy = 'no-referrer'
      nav.append(link)
    }
    this.shadowRoot.append(style, nav)
  }
}
if (!customElements.get('specscore-review-links')) customElements.define('specscore-review-links', StudioReviewLinks)
