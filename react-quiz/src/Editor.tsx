import { useEffect, useRef, useState } from 'react'
import { authoringPost, defaultGeneratorURL, generate } from './authoring'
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
type Tab = 'first' | 'double' | 'final' | 'tiebreakers'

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
  const activeNames = [
    ...activeBoards(draft, full).flatMap(board => board.map(item => item.name)),
    ...(full ? [draft.final.category] : []),
  ]
  const blankCount = activeNames.filter(name => !name.trim()).length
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

  const settings = { difficulty, instructions }

  function suggest(replaceSelected = false) {
    if (replaceSelected && visibleClues(draft).some(hasContent) &&
      !confirm('Replace this category and clear its clues?')) return
    void run(async signal => {
      setProgress('Generating category names…')
      const includeFinal = replaceSelected ? tab === 'final' : full && !draft.final.category.trim()
      const { categories } = await generate(
        { kind: 'categories', count: replaceSelected ? 1 : blankCount },
        includeFinal
          ? { ...settings, instructions: [instructions.trim(), 'Make the last category suitable for a single challenging final clue.'].filter(Boolean).join('\n') }
          : settings,
        activeNames, signal,
      )
      const copy = structuredClone(draft)
      if (replaceSelected && tab === 'final') {
        copy.final = { category: categories![0], clue: blankClue() }
      } else if (replaceSelected) {
        copy.boards[round][column] = { name: categories![0], clues: Array.from({ length: 5 }, blankClue) }
      } else {
        let next = 0
        for (const board of activeBoards(copy, full)) {
          for (const item of board) {
            if (item.name.trim()) continue
            item.name = categories![next++]
            item.clues = Array.from({ length: 5 }, blankClue)
          }
        }
        if (full && !copy.final.category.trim()) {
          copy.final = { category: categories![next], clue: blankClue() }
        }
      }
      setDraft(copy)
    })
  }

  function fillClues(singleRow?: number) {
    if (singleRow !== undefined && hasContent(visibleClues(draft)[singleRow]) &&
      !confirm('Replace this clue and its answers?')) return

    void run(async signal => {
      const copy = structuredClone(draft)
      const finalGuidance = 'This is the final clue. Aim for a substantial clue with one clear answer.'
      const spareGuidance = 'Write standalone sudden-death clues on varied topics with short, unambiguous spoken answers.'

      async function fill(items: Clue[], name: string, guidance = '', row?: number) {
        const missing = row === undefined ? items.filter(needsClue) : [items[row]]
        if (!missing.length) return
        setProgress('Generating clues for ' + name + '…')
        const count = missing.length % 2 === 0 ? missing.length + 1 : missing.length
        const result = await generate(
          { kind: 'clues', count, category: name },
          { ...settings, instructions: [instructions.trim(), guidance].filter(Boolean).join('\n') },
          activeClues(copy, full).map(clue => clue.text), signal,
        )
        missing.forEach((clue, i) => {
          const generated = result.clues![i]
          Object.assign(clue, generated, { variants: generated.variants ?? [] })
        })
        setDraft(structuredClone(copy))
      }

      if (singleRow !== undefined) {
        if (tab === 'final') await fill([copy.final.clue], copy.final.category, finalGuidance, singleRow)
        else if (tab === 'tiebreakers') await fill(copy.tiebreakers, 'Mixed trivia', spareGuidance, singleRow)
        else await fill(copy.boards[round][column].clues, category.name, '', singleRow)
        return
      }

      for (const board of activeBoards(copy, full)) {
        for (const item of board) await fill(item.clues, item.name)
      }
      if (full) await fill([copy.final.clue], copy.final.category, finalGuidance)
      await fill(copy.tiebreakers, 'Mixed trivia', spareGuidance)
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
      <label>Optional instructions
        <textarea rows={2} maxLength={500} value={instructions} onChange={e => setInstructions(e.target.value)} />
      </label>
    </fieldset>
    <fieldset className="actions" disabled={busy}>
      <button onClick={resetDraft}>Start with blank boards</button>
      <button disabled={!ready || blankCount === 0} onClick={() => suggest()}>Generate the rest</button>
      <button className="gold" disabled={!ready || blankCount > 0 || missingClues === 0}
        onClick={() => fillClues()}>Generate missing clues</button>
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
          onGenerate={() => fillClues(i)} />)}
    </fieldset>
  </main>
}
