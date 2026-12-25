import { useEffect, useRef, useState } from 'react'
import { authoringPost, defaultGeneratorURL, generate } from './authoring'
import type { Category, Clue } from './useLobby'

type Props = {
  initial: Category[][]
  full: boolean
  connected: boolean
  status: string
  authoringURL?: string
  send: (action: string, value?: string) => void
}

function blankClues(): Clue[] {
  return Array.from({ length: 5 }, () => ({ text: '', answer: '' }))
}
const needsClue = (clue: Clue) => !clue.text.trim() || !clue.answer.trim()

export default function Editor({ initial, full, connected, status, authoringURL, send }: Props) {
  const [draft, setDraft] = useState(initial)
  const [round, setRound] = useState(0)
  const [column, setColumn] = useState(0)
  const [url, setURL] = useState(authoringURL ?? defaultGeneratorURL)
  const [token, setToken] = useState('')
  const [difficulty, setDifficulty] = useState('normal')
  const [instructions, setInstructions] = useState('')
  const [progress, setProgress] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const controller = useRef<AbortController | null>(null)
  useEffect(() => () => controller.current?.abort(), [])

  const activeRound = full ? round : 0
  const category = draft[activeRound][column]
  const active = draft.slice(0, full ? 2 : 1).flat()
  const blankCount = active.filter(item => !item.name.trim()).length
  const missingClues = active.reduce((count, item) => count + item.clues.filter(needsClue).length, 0)
  const ready = connected && Boolean(authoringURL)

  function edit(change: (item: Category) => void) {
    setDraft(current => {
      const copy = structuredClone(current)
      change(copy[activeRound][column])
      return copy
    })
  }

  async function run(work: (signal: AbortSignal) => Promise<void>) {
    if (controller.current) return
    const job = new AbortController()
    controller.current = job
    setBusy(true)
    setError('')
    try {
      await work(job.signal)
    } catch (problem) {
      if (!job.signal.aborted) setError(problem instanceof Error ? problem.message : 'Generation failed.')
    } finally {
      controller.current = null
      setProgress('')
      setBusy(false)
    }
  }

  const settings = { difficulty, instructions }

  function suggest(replaceSelected = false) {
    if (replaceSelected && category.clues.some(clue => clue.text.trim() || clue.answer.trim()) &&
      !confirm('Replace this category and clear its clues?')) return
    void run(async signal => {
      setProgress('Generating category names…')
      const { categories } = await generate(
        { kind: 'categories', count: replaceSelected ? 1 : blankCount }, settings,
        active.map(item => item.name), signal,
      )
      const copy = structuredClone(draft)
      if (replaceSelected) {
        copy[activeRound][column] = { name: categories![0], clues: blankClues() }
      } else {
        let next = 0
        for (const board of copy.slice(0, full ? 2 : 1)) {
          for (const item of board) {
            if (item.name.trim()) continue
            item.name = categories![next++]
            item.clues = blankClues()
          }
        }
      }
      setDraft(copy)
    })
  }

  function fillClues(singleRow?: number) {
    if (singleRow !== undefined && !needsClue(category.clues[singleRow]) &&
      !confirm('Replace this clue and its answers?')) return
    void run(async signal => {
      const copy = structuredClone(draft)
      for (const [r, board] of copy.slice(0, full ? 2 : 1).entries()) {
        for (const [c, item] of board.entries()) {
          if (singleRow !== undefined && (r !== activeRound || c !== column)) continue
          const slots = singleRow === undefined
            ? item.clues.flatMap((clue, i) => needsClue(clue) ? [i] : [])
            : [singleRow]
          if (!slots.length) continue
          setProgress('Generating clues for ' + item.name + '…')
          const count = slots.length % 2 === 0 ? slots.length + 1 : slots.length
          const excluded = copy.flatMap(board => board.flatMap(cat => cat.clues.map(clue => clue.text)))
          const result = await generate(
            { kind: 'clues', count, category: item.name },
            settings, excluded, signal,
          )
          slots.forEach((slot, i) => { item.clues[slot] = result.clues![i] })
          setDraft(structuredClone(copy))
        }
      }
    })
  }

  function save() {
    const clean = structuredClone(draft)
    for (const board of clean) for (const item of board) for (const clue of item.clues) {
      clue.variants = clue.variants?.map(value => value.trim()).filter(Boolean)
    }
    send('save', JSON.stringify(clean))
  }

  return <main className="editor">
    <p>Private · Laptop only</p>
    <h1>Edit boards</h1>
    <nav>
      <button onClick={() => send('discard')} disabled={!connected || busy}>Discard changes</button>
      <button className="gold" onClick={save} disabled={!connected || busy}>Apply changes</button>
    </nav>
    <div role="alert">{error || status}</div>
    {progress && <div className="actions" role="status">
      {progress} <button onClick={() => controller.current?.abort()}>Cancel</button>
    </div>}

    <details className="panel authoring-settings">
      <summary>AI generator{authoringURL && ' · Connected'}</summary>
      <form onSubmit={event => {
        event.preventDefault()
        void run(async signal => {
          await authoringPost('config', { url, token }, signal)
          setToken('')
        })
      }}>
        <label>Generator HTTPS URL
          <input type="url" value={url} onChange={e => setURL(e.target.value)}
            disabled={busy} placeholder="https://your-service.run.app" required />
        </label>
        <label>Quiz Night access token
          <input type="password" value={token} onChange={e => setToken(e.target.value)}
            disabled={busy} minLength={32} maxLength={256} autoComplete="off" required />
        </label>
        <div>The token stays on this laptop for the current session.</div>
        <div className="actions">
          <button disabled={!connected || busy}>Connect generator</button>
          {authoringURL && <button type="button" disabled={!connected || busy}
            onClick={() => void run(signal => authoringPost('config', { url: '', token: '' }, signal))}>
            Disconnect
          </button>}
        </div>
      </form>
    </details>

    <fieldset className="actions" disabled={busy}>
      <label>Difficulty <select value={difficulty} onChange={e => setDifficulty(e.target.value)}>
        <option value="easy">Easy</option>
        <option value="normal">Normal</option>
        <option value="hard">Hard</option>
      </select></label>
      <label>Optional instructions
        <textarea rows={2} maxLength={500} value={instructions} onChange={e => setInstructions(e.target.value)} />
      </label>
    </fieldset>
    <fieldset className="actions" disabled={busy}>
      <button onClick={() => {
        if (!confirm('Clear the categories and clues for the selected game format?')) return
        setDraft(current => current.map((board, i) => i === 0 || full
          ? board.map(() => ({ name: '', clues: blankClues() }))
          : board))
      }}>Start with blank boards</button>
      <button disabled={!ready || blankCount === 0} onClick={() => suggest()}>Generate the rest</button>
      <button className="gold" disabled={!ready || blankCount > 0 || missingClues === 0}
        onClick={() => fillClues()}>Generate missing clues</button>
    </fieldset>

    {full && <div className="actions">
      {['Round one', 'Double Jeopardy'].map((name, i) =>
        <button key={name} aria-pressed={activeRound === i} disabled={busy}
          onClick={() => setRound(i)}>{name}</button>)}
    </div>}
    <div className="categories">
      {draft[activeRound].map(({ name }, i) =>
        <button key={i} aria-pressed={column === i} disabled={busy} onClick={() => setColumn(i)}>
          {name || 'Category ' + (i + 1)}
        </button>)}
    </div>
    <fieldset className="panel editor-content" disabled={busy}>
      <label>Category title
        <input maxLength={48} value={category.name}
          onChange={e => edit(item => { item.name = e.target.value })} />
      </label>
      <button disabled={!ready} onClick={() => suggest(true)}>Suggest a different category</button>
      {category.clues.map((clue, i) =>
        <div className="editor-row" key={i}>
          <strong>${(activeRound + 1) * (i + 1) * 200}</strong>
          <label>Clue
            <textarea rows={2} maxLength={400} value={clue.text}
              onChange={e => edit(item => { item.clues[i].text = e.target.value })} />
          </label>
          <div className="editor-answers">
            <label>Expected answer
              <input maxLength={160} value={clue.answer}
                onChange={e => edit(item => { item.clues[i].answer = e.target.value })} />
            </label>
            <label>Acceptable variants (one per line)
              <textarea rows={2} maxLength={482} value={clue.variants?.join('\n') ?? ''}
                onChange={e => edit(item => { item.clues[i].variants = e.target.value.split('\n') })} />
            </label>
            <button disabled={!ready || !category.name.trim()} onClick={() => fillClues(i)}>
              {needsClue(clue) ? 'Generate clue' : 'Regenerate clue'}
            </button>
          </div>
        </div>)}
    </fieldset>
  </main>
}
