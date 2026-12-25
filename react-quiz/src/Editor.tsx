import { useState } from 'react'
import type { Category } from './useLobby'

type Props = {
  initial: Category[][]
  full: boolean
  connected: boolean
  status: string
  send: (action: string, value?: string) => void
}

export default function Editor({ initial, full, connected, status, send }: Props) {
  const [draft, setDraft] = useState(initial)
  const [round, setRound] = useState(0)
  const [column, setColumn] = useState(0)
  const category = draft[round][column]

  function edit(change: (item: Category) => void) {
    const copy = structuredClone(draft)
    change(copy[round][column])
    setDraft(copy)
  }

  return <main className="editor">
    <p>Private · Laptop only</p>
    <h1>Edit boards</h1>
    <nav>
      <button onClick={() => send('discard')} disabled={!connected}>Discard changes</button>
      <button className="gold" onClick={() => send('save', JSON.stringify(draft))}
        disabled={!connected}>Apply changes</button>
    </nav>
    <div role="alert">{status}</div>
    {full && <div className="actions">
      {['Round one', 'Double Jeopardy'].map((name, i) =>
        <button key={name} aria-pressed={round === i} onClick={() => setRound(i)}>{name}</button>)}
    </div>}
    <div className="categories">
      {draft[round].map(({ name }, i) =>
        <button key={i} aria-pressed={column === i} onClick={() => setColumn(i)}>
          {i + 1}. {name || 'Untitled'}
        </button>)}
    </div>
    <div className="panel">
      <label>Category title
        <input maxLength={48} value={category.name}
          onChange={e => edit(item => { item.name = e.target.value })} />
      </label>
      {category.clues.map((clue, i) =>
        <div className="editor-row" key={i}>
          <strong>${(round + 1) * (i + 1) * 200}</strong>
          <label>Clue
            <textarea rows={2} maxLength={400} value={clue.text}
              onChange={e => edit(item => { item.clues[i].text = e.target.value })} />
          </label>
          <label>Answer
            <input maxLength={160} value={clue.answer}
              onChange={e => edit(item => { item.clues[i].answer = e.target.value })} />
          </label>
        </div>)}
    </div>
  </main>
}
