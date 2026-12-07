// Source of truth for the CodeGrapher comparison view. Consumers bundle this ES
// module locally. It reads a user-selected JSON file or a supplied JS object.
const statuses = new Set(['added', 'removed', 'modified'])
const string = (value) => typeof value === 'string'
const record = (value) =>
  value !== null && typeof value === 'object' && !Array.isArray(value)
const revision = (value) =>
  record(value) &&
  string(value.ref) &&
  (value.commit === undefined || string(value.commit))
const symbol = (value) =>
  record(value) &&
  ['name', 'qualifiedName', 'kind', 'filePath'].every((key) =>
    string(value[key]),
  ) &&
  Number.isInteger(value.startLine) &&
  Number.isInteger(value.endLine) &&
  (value.signature === undefined || string(value.signature))
const list = (value, valid) => Array.isArray(value) && value.every(valid)

export function validateComparison(value) {
  if (
    !record(value) ||
    value.schemaVersion !== 1 ||
    !revision(value.base) ||
    !revision(value.head) ||
    !list(
      value.files,
      (item) => record(item) && statuses.has(item.status) && string(item.path),
    ) ||
    !list(
      value.symbols,
      (item) =>
        record(item) &&
        statuses.has(item.status) &&
        (item.status === 'added' ? item.before == null : symbol(item.before)) &&
        (item.status === 'removed' ? item.after == null : symbol(item.after)),
    ) ||
    !list(
      value.relationships,
      (item) =>
        record(item) &&
        ['added', 'removed'].includes(item.status) &&
        ['kind', 'source', 'target'].every((key) => string(item[key])),
    ) ||
    !list(value.warnings, string)
  ) {
    throw new Error(
      'Choose a CodeGrapher comparison JSON file with schemaVersion 1.',
    )
  }
  return value
}

const el = (tag, text, className) => {
  const node = document.createElement(tag)
  if (text !== undefined) node.textContent = text
  if (className) node.className = className
  return node
}
const quote = (value) => "'" + value.replaceAll("'", "'\\''") + "'"
const revisionName = (state) =>
  state.ref + (state.commit ? ' · ' + state.commit.slice(0, 12) : '')
const symbolText = (item) =>
  [
    item.kind + ' ' + (item.qualifiedName || item.name),
    item.filePath + ':' + item.startLine + '–' + item.endLine,
    item.signature,
  ]
    .filter(Boolean)
    .join('\n')

const style = `
:host{display:block;color:inherit;font:inherit;min-width:0}
*{box-sizing:border-box}
section{padding:1rem clamp(.8rem,3vw,1.4rem);border:1px solid color-mix(in srgb,currentColor 32%,transparent);border-radius:.7rem;overflow-wrap:anywhere}
h2,h3,p{margin:0 0 .65rem}h2{font-size:1.25rem}h3{font-size:1rem}
code,.value{font: .85rem/1.5 ui-monospace,monospace;white-space:pre-wrap;overflow-wrap:anywhere}
input,select,button{font:inherit;color:inherit;max-width:100%}
select,button{color:CanvasText;background:Canvas;border:1px solid GrayText;border-radius:.3rem;padding:.25rem .4rem}
.controls{display:flex;align-items:center;gap:.8rem;flex-wrap:wrap;margin:.8rem 0}.controls label{display:grid;gap:.25rem;font-size:.88rem}
.artifact{display:block;margin:.5rem 0 .9rem}.note{font-size:.87rem}
.summary{font-weight:600}.group{margin-top:1rem}.row{display:grid;grid-template-columns:5rem 1fr;gap:.6rem;padding:.45rem 0;border-top:1px solid color-mix(in srgb,currentColor 20%,transparent)}
.status{font-size:.83rem;font-weight:650;text-transform:capitalize}.sides{display:grid;gap:.3rem}.field{display:block;font:600 .77rem/1.5 system-ui}.more{margin-top:.5rem}
:focus-visible{outline:2px solid currentColor;outline-offset:3px}
`

export class RepositoryComparison extends HTMLElement {
  static observedAttributes = ['base-ref', 'head-ref', 'repository']
  #report = null
  #error = ''
  #fileGeneration = 0
  #status = 'all'
  #limits = new Map()
  #result
  #command
  #selection
  #message

  constructor() {
    super()
    const root = this.attachShadow({ mode: 'open' })
    const css = el('style', style)
    const panel = el('section')
    const title = el('h2', 'Code comparison')
    this.#selection = el('p')
    const instructions = el(
      'p',
      'From the repository, save a comparison and choose the JSON file here. The file stays in this tab.',
      'note',
    )
    this.#command = el('code', '', 'artifact')
    const label = el('label', 'Open comparison JSON ')
    const file = el('input')
    file.type = 'file'
    file.accept = '.json,application/json'
    file.addEventListener('change', async () => {
      const current = ++this.#fileGeneration
      const selected = file.files?.[0]
      if (!selected) return
      file.value = ''
      try {
        if (selected.size > 16 * 1024 * 1024)
          throw new Error('Choose a comparison smaller than 16 MiB.')
        const text = await selected.text()
        if (current === this.#fileGeneration)
          this.#replace(validateComparison(JSON.parse(text)), '')
      } catch (error) {
        if (current === this.#fileGeneration)
          this.#replace(
            null,
            error instanceof SyntaxError
              ? 'The file does not contain valid JSON.'
              : error.message,
          )
      }
    })
    label.append(file)
    this.#message = el('p', '', 'note')
    this.#message.setAttribute('role', 'status')
    this.#result = el('div')
    panel.append(
      title,
      this.#selection,
      instructions,
      this.#command,
      label,
      this.#message,
      this.#result,
    )
    root.append(css, panel)
  }

  connectedCallback() {
    // Support hosts which set the property before this module was registered.
    if (Object.hasOwn(this, 'comparison')) {
      const data = this.comparison
      delete this.comparison
      this.comparison = data
    }
    this.#context()
  }
  attributeChangedCallback(name, previous, next) {
    if (previous !== next) {
      ++this.#fileGeneration
      if (this.#report || this.#error) this.#replace(null, '')
    }
    this.#context()
  }
  set comparison(value) {
    ++this.#fileGeneration
    if (value == null) return this.#replace(null, '')
    try {
      this.#replace(validateComparison(value), '')
    } catch (error) {
      this.#replace(null, error.message)
    }
  }
  get comparison() {
    return this.#report
  }
  #context() {
    const base = this.getAttribute('base-ref') || 'HEAD'
    const head = this.getAttribute('head-ref') || 'WORKTREE'
    const repo = this.getAttribute('repository')
    this.#selection.textContent = [repo, base + ' → ' + head]
      .filter(Boolean)
      .join(' · ')
    this.#command.textContent =
      'codegrapher compare --path . --base=' +
      quote(base) +
      ' --head=' +
      quote(head) +
      ' --format json > comparison.json'
  }
  #replace(report, error) {
    this.#report = report
    this.#error = error
    this.#status = 'all'
    this.#limits.clear()
    this.#render()
  }
  #render() {
    const result = this.#result
    result.replaceChildren()
    const report = this.#report
    this.#message.textContent =
      this.#error ||
      (report
        ? 'Loaded ' +
          revisionName(report.base) +
          ' → ' +
          revisionName(report.head)
        : '')
    if (!report) return
    const counts = [
      report.files.length + ' files',
      report.symbols.length + ' symbols',
      report.relationships.length + ' relationships',
    ]
    result.append(el('p', counts.join(' · '), 'summary'))
    for (const warning of report.warnings)
      result.append(el('p', warning, 'note'))
    const controls = el('div', undefined, 'controls')
    const label = el('label', 'Show changes')
    const select = el('select')
    for (const value of ['all', ...statuses]) {
      const option = el(
        'option',
        value === 'all'
          ? 'All statuses'
          : value[0].toUpperCase() + value.slice(1),
      )
      option.value = value
      select.append(option)
    }
    select.value = this.#status
    select.addEventListener('change', () => {
      this.#status = select.value
      this.#limits.clear()
      this.#render()
      this.#result.querySelector('select').focus()
    })
    label.append(select)
    controls.append(label)
    result.append(controls)
    const sections = [
      ['Files', report.files, (item) => el('span', item.path, 'value')],
      [
        'Symbols',
        report.symbols,
        (item) => {
          const node = el('div', undefined, 'sides')
          for (const key of ['before', 'after'])
            if (item[key]) {
              const side = el('div')
              side.append(
                el('span', key === 'before' ? 'Before' : 'After', 'field'),
                el('span', symbolText(item[key]), 'value'),
              )
              node.append(side)
            }
          if (
            item.before &&
            item.after &&
            symbolText(item.before) === symbolText(item.after)
          ) {
            node.append(
              el(
                'span',
                'The declaration and location are unchanged. View the source diff to inspect the implementation.',
                'note',
              ),
            )
          }
          return node
        },
      ],
      [
        'Relationships',
        report.relationships,
        (item) => {
          const node = el('div', undefined, 'sides')
          node.append(
            el(
              'span',
              item.source + ' → ' + item.target + ' (' + item.kind + ')',
              'value',
            ),
          )
          const evidence =
            item.evidence === 'reference'
              ? 'Named reference'
              : item.evidence === 'extracted'
                ? 'Extracted relationship'
                : ''
          if (item.filePath || evidence)
            node.append(
              el(
                'span',
                [evidence, item.filePath].filter(Boolean).join(' · '),
                'note',
              ),
            )
          return node
        },
      ],
    ]
    for (const [title, items, render] of sections) {
      const filtered = items.filter(
        (item) => this.#status === 'all' || this.#status === item.status,
      )
      const group = el('div', undefined, 'group')
      group.append(el('h3', title + ' (' + filtered.length + ')'))
      if (!filtered.length)
        group.append(el('p', 'No matching changes.', 'note'))
      const limit = this.#limits.get(title) || 50
      for (const item of filtered.slice(0, limit)) {
        const row = el('div', undefined, 'row')
        row.append(el('span', item.status, 'status'), render(item))
        group.append(row)
      }
      if (limit < filtered.length) {
        const more = el('button', 'Show more ' + title.toLowerCase(), 'more')
        more.type = 'button'
        more.addEventListener('click', () => {
          this.#limits.set(title, limit + 50)
          this.#render()
          const target =
            this.#result.querySelectorAll('.group')[
              sections.findIndex(([name]) => name === title)
            ]
          target.tabIndex = -1
          target.focus()
        })
        group.append(more)
      }
      result.append(group)
    }
  }
}
if (!customElements.get('codegrapher-comparison'))
  customElements.define('codegrapher-comparison', RepositoryComparison)
