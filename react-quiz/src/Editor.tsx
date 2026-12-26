import { useEffect, useRef, useState } from 'react'
import { authoringPost, defaultGeneratorURL, generate } from './authoring'
import type { GenerationTarget } from './authoring'
import { downloadGameFile } from './gameFiles'
import type { Clue, GameContent } from './useLobby'

type Props = {
  initial: GameContent
  full: boolean
  connected: boolean
  status: string
  authoringURL?: string
  send: (action: string, value?: string) => void
}

const blankClue = (): Clue => ({ text: '', answer: '' })
const needsClue = (clue: Clue) => !clue.text.trim() || !clue.answer.trim()
const hasContent = (clue: Clue) => Boolean(clue.text.trim() || clue.answer.trim())
const activeBoards = (draft: GameContent, full: boolean) => draft.boards.slice(0, full ? 2 : 1)
const activeClues = (draft: GameContent, full: boolean) => [
  ...activeBoards(draft, full).flatMap(board => board.flatMap(category => category.clues)),
  ...(full ? [draft.final.clue] : []),
  ...draft.tiebreakers,
]
type Tab = GenerationTarget

const targetLabels: Record<GenerationTarget, string> = {
  first: 'Round one', double: 'Double Jeopardy', final: 'Final Jeopardy', tiebreakers: 'Tiebreakers',
}

const categoryNames = (draft: GameContent, full: boolean) => [
  ...activeBoards(draft, full).flatMap(board => board.map(item => item.name)),
  ...(full ? [draft.final.category] : []),
]

function ClueEditor({ clue, label, canGenerate, onEdit, onGenerate }: {
  clue: Clue
  label: string
  canGenerate: boolean
  onEdit: (value: Partial<Clue>) => void
  onGenerate: () => void
}) {
  return <div className="editor-row">
    <strong>{label}</strong>
    <label>Clue
      <textarea rows={2} maxLength={400} value={clue.text}
        onChange={e => onEdit({ text: e.target.value })} />
    </label>
    <div className="editor-answers">
      <label>Expected answer
        <input maxLength={160} value={clue.answer}
          onChange={e => onEdit({ answer: e.target.value })} />
      </label>
      <label>Acceptable variants (one per line)
        <textarea rows={2} maxLength={482} value={clue.variants?.join('\n') ?? ''}
          onChange={e => onEdit({ variants: e.target.value.split('\n') })} />
      </label>
      <button disabled={!canGenerate} onClick={onGenerate}>
        {needsClue(clue) ? 'Generate clue' : 'Regenerate clue'}
      </button>
    </div>
  </div>
}

export default function Editor({ initial, full, connected, status, authoringURL, send }: Props) {
  const [draft, setDraft] = useState(initial)
  const [selectedTab, setTab] = useState<Tab>('first')
  const [column, setColumn] = useState(0)
  const [url, setURL] = useState(authoringURL ?? defaultGeneratorURL)
  const [token, setToken] = useState('')
  const [difficulty, setDifficulty] = useState('normal')
  const [instructions, setInstructions] = useState('')
  const [verifyOnline, setVerifyOnline] = useState(false)
  const [sources, setSources] = useState<string[]>([])
  const [progress, setProgress] = useState('')
  const [error, setError] = useState('')
  const [fileStatus, setFileStatus] = useState('')
  const [busy, setBusy] = useState(false)
  const controller = useRef<AbortController | null>(null)
  useEffect(() => () => controller.current?.abort(), [])

  const tab = full || selectedTab === 'tiebreakers' ? selectedTab : 'first'
  const round = tab === 'double' ? 1 : 0
  const onBoard = tab === 'first' || tab === 'double'
  const category = draft.boards[round][column]
  const blankCount = categoryNames(draft, full).filter(name => !name.trim()).length
  const missingClues = activeClues(draft, full).filter(needsClue).length
  const ready = connected && Boolean(authoringURL)

  function edit(change: (value: GameContent) => void) {
    setDraft(current => {
      const copy = structuredClone(current)
      change(copy)
      return copy
    })
  }

  function visibleClues(value: GameContent) {
    if (tab === 'final') return [value.final.clue]
    if (tab === 'tiebreakers') return value.tiebreakers
    return value.boards[round][column].clues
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

  const settings = { difficulty, instructions, verifyOnline }

  function suggest(replaceSelected = false) {
    if (replaceSelected && visibleClues(draft).some(hasContent) &&
      !confirm('Replace this category and clear its clues?')) return

    void run(async signal => {
      const copy = structuredClone(draft)

      async function suggestNames(count: number, target: GenerationTarget) {
        setProgress('Generating categories for ' + targetLabels[target] + '…')
        const { categories } = await generate(
          { kind: 'categories', count }, settings, target, categoryNames(copy, full), signal,
        )
        return categories!
      }

      if (replaceSelected) {
        const [name] = await suggestNames(1, tab)
        if (tab === 'final') copy.final = { category: name, clue: blankClue() }
        else copy.boards[round][column] = { name, clues: Array.from({ length: 5 }, blankClue) }
        setDraft(copy)
        return
      }

      for (const [index, board] of activeBoards(copy, full).entries()) {
        const empty = board.filter(item => !item.name.trim())
        if (!empty.length) continue
        const names = await suggestNames(empty.length, index === 0 ? 'first' : 'double')
        empty.forEach((item, slot) => {
          item.name = names[slot]
          item.clues = Array.from({ length: 5 }, blankClue)
        })
        setDraft(structuredClone(copy))
      }

      if (full && !copy.final.category.trim()) {
        const [name] = await suggestNames(1, 'final')
        copy.final = { category: name, clue: blankClue() }
        setDraft(copy)
      }
    })
  }

  function fillClues(mode: 'missing' | 'all' = 'missing', singleRow?: number) {
    if (mode === 'all' && !confirm('Replace all clues and answers for this game? Category names will stay.')) return
    if (singleRow !== undefined && hasContent(visibleClues(draft)[singleRow]) &&
      !confirm('Replace this clue and its answers?')) return

    void run(async signal => {
      const copy = structuredClone(draft)

      async function fill(items: Clue[], name: string, target: GenerationTarget, row?: number) {
        const selected = row !== undefined ? [items[row]] : mode === 'all' ? items : items.filter(needsClue)
        if (!selected.length) return
        setProgress('Generating ' + targetLabels[target] + ' clues for ' + name + '…')
        const count = selected.length % 2 === 0 ? selected.length + 1 : selected.length
        const result = await generate(
          {
            kind: 'clues', count, category: name,
            values: target === 'first' || target === 'double'
              ? selected.map(clue => (items.indexOf(clue) + 1) * (target === 'double' ? 400 : 200))
              : undefined,
          }, settings, target,
          activeClues(copy, full).map(clue => clue.text), signal,
        )
        setSources(result.sources ?? [])
        selected.forEach((clue, i) => {
          const generated = result.clues![i]
          Object.assign(clue, generated, { variants: generated.variants ?? [] })
        })
        setDraft(structuredClone(copy))
      }

      if (singleRow !== undefined) {
        if (tab === 'final') await fill([copy.final.clue], copy.final.category, tab, singleRow)
        else if (tab === 'tiebreakers') await fill(copy.tiebreakers, 'Mixed trivia', tab, singleRow)
        else await fill(copy.boards[round][column].clues, category.name, tab, singleRow)
        return
      }

      for (const [index, board] of activeBoards(copy, full).entries()) {
        for (const item of board) await fill(item.clues, item.name, index === 0 ? 'first' : 'double')
      }
      if (full) await fill([copy.final.clue], copy.final.category, 'final')
      await fill(copy.tiebreakers, 'Mixed trivia', 'tiebreakers')
    })
  }

  function cleanDraft() {
    const clean = structuredClone(draft)
    for (const clue of activeClues(clean, full)) {
      clue.variants = clue.variants?.map(value => value.trim()).filter(Boolean)
    }
    return clean
  }

  function save() {
    setError('')
    send('save', JSON.stringify(cleanDraft()))
  }

  function download() {
    setFileStatus('')
    void run(async signal => {
      await downloadGameFile(cleanDraft(), full, signal)
      setFileStatus('Download started. You can still apply this board to play now.')
    })
  }

  function resetDraft() {
    if (!confirm('Clear the categories and clues for the selected game format, including tiebreakers?')) return
    edit(copy => {
      for (const board of activeBoards(copy, full)) {
        for (const item of board) {
          item.name = ''
          item.clues = Array.from({ length: 5 }, blankClue)
        }
      }
      if (full) copy.final = { category: '', clue: blankClue() }
      copy.tiebreakers = copy.tiebreakers.map(blankClue)
    })
  }

  const tabs: { id: Tab; label: string }[] = [
    { id: 'first', label: 'Round one' },
    ...(full ? [{ id: 'double', label: 'Double Jeopardy' }, { id: 'final', label: 'Final Jeopardy' }] as const : []),
    { id: 'tiebreakers', label: 'Tiebreakers' },
  ]

  return <main className="editor">
    <p>Private · Laptop only</p>
    <h1>Edit boards</h1>
    <nav>
      <button onClick={() => send('discard')} disabled={!connected || busy}>Discard changes</button>
      <button onClick={download} disabled={!connected || busy}>Save game file</button>
      <button className="gold" onClick={save} disabled={!connected || busy}>Apply changes</button>
    </nav>
    <div role="alert">{error || status}</div>
    {fileStatus && <div role="status">{fileStatus}</div>}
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
      <label>Optional instructions for all rounds
        <textarea rows={2} maxLength={500} value={instructions} onChange={e => setInstructions(e.target.value)} />
      </label>
      <label className="verify-clues">
        <input type="checkbox" checked={verifyOnline} onChange={e => setVerifyOnline(e.target.checked)} />
        Check clue facts online (extra API charges)
      </label>
    </fieldset>
    {connected && !authoringURL && <p>Connect the AI generator to generate categories or clues.</p>}
    {ready && blankCount > 0 && <p>Fill all category names before generating clues.</p>}
    {sources.length > 0 && <details className="panel">
      <summary>Sources checked for the latest clues</summary>
      <ul>
        {sources.map(source => <li key={source}>
          <a href={source} target="_blank" rel="noopener noreferrer">{new URL(source).hostname}</a>
        </li>)}
      </ul>
    </details>}
    <fieldset className="actions" disabled={busy}>
      <button onClick={resetDraft}>Start with blank boards</button>
      <button disabled={!ready || blankCount === 0} onClick={() => suggest()}>Generate the rest</button>
      <button className="gold" disabled={!ready || blankCount > 0 || missingClues === 0}
        onClick={() => fillClues()}>Generate missing clues</button>
      <button disabled={!ready || blankCount > 0 || !activeClues(draft, full).some(hasContent)}
        onClick={() => fillClues('all')}>Regenerate all clues</button>
    </fieldset>

    <div className="actions" role="group" aria-label="Content to edit">
      {tabs.map(({ id, label }) =>
        <button key={id} aria-pressed={tab === id} disabled={busy}
          onClick={() => setTab(id)}>{label}</button>)}
    </div>
    {onBoard && <div className="categories">
      {draft.boards[round].map(({ name }, i) =>
        <button key={i} aria-pressed={column === i} disabled={busy} onClick={() => setColumn(i)}>
          {name || 'Category ' + (i + 1)}
        </button>)}
    </div>}
    <fieldset className="panel editor-content" disabled={busy}>
      {tab !== 'tiebreakers' && <>
        <label>{tab === 'final' ? 'Final category' : 'Category title'}
          <input maxLength={48} value={tab === 'final' ? draft.final.category : category.name}
            onChange={e => edit(copy => {
              if (tab === 'final') copy.final.category = e.target.value
              else copy.boards[round][column].name = e.target.value
            })} />
        </label>
        <button disabled={!ready} onClick={() => suggest(true)}>Suggest a different category</button>
      </>}
      {visibleClues(draft).map((clue, i) =>
        <ClueEditor key={tab + '-' + i} clue={clue}
          label={tab === 'final' ? 'Final clue' : tab === 'tiebreakers' ? 'Clue ' + (i + 1) :
            '$' + (round + 1) * (i + 1) * 200}
          canGenerate={ready && (tab === 'tiebreakers' ||
            Boolean((tab === 'final' ? draft.final.category : category.name).trim()))}
          onEdit={value => edit(copy => Object.assign(visibleClues(copy)[i], value))}
          onGenerate={() => fillClues('missing', i)} />)}
    </fieldset>
  </main>
}
