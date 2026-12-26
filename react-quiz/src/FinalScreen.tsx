import { useState } from 'react'
import { Countdown, money } from './Board'
import type { Lobby } from './useLobby'

type Props = {
  room: Lobby
  host: boolean
  connected: boolean
  send: (action: string, value?: string) => void
}

type Personal = NonNullable<NonNullable<Lobby['final']>['personal']>

function ResponseForm({ personal, connected, send }: {
  personal: Personal
  connected: boolean
  send: Props['send']
}) {
  const [response, setResponse] = useState(personal.response)
  const saved = personal.response === response

  return <form onSubmit={event => {
    event.preventDefault()
    send('finalResponse', response)
  }}>
    <label htmlFor="final-response">Your response</label>
    <textarea id="final-response" rows={3} maxLength={300} value={response}
      disabled={!connected} onChange={event => {
        const value = event.target.value
        setResponse(value)
        send('finalResponse', value)
      }} />
    <div role="status">{saved ? 'Saved automatically' : 'Waiting for the server to save'}</div>
    {!saved && <button disabled={!connected}>Retry save</button>}
  </form>
}

export default function FinalScreen({ room, host, connected, send }: Props) {
  const final = room.final!
  const phase = room.game!.phase
  const { personal, reveal } = final
  const missing = final.statuses.filter(entry => !entry.submitted).length

  return <main className="game final">
    <p>Final Jeopardy</p>
    <h1>{final.category}</h1>
    {final.clue && <div className="clue">{final.clue}</div>}

    {phase === 'finalWager' && <>
      {personal && <form onSubmit={event => {
        event.preventDefault()
        const amount = new FormData(event.currentTarget).get('wager')
        send('finalWager', String(amount))
      }}>
        <label htmlFor="final-wager">Wager $0 to {money(personal.maxWager)}</label>
        <input id="final-wager" name="wager" type="number" inputMode="numeric"
          min={0} max={personal.maxWager} step={1} defaultValue={personal.wagered ? personal.wager : ''}
          required disabled={!connected} />
        <button className="gold" disabled={!connected}>
          {personal.wagered ? 'Update wager' : 'Save wager'}
        </button>
        {personal.wagered && <div role="status">Saved wager {money(personal.wager)}</div>}
      </form>}
      {room.you && !personal && <p>Only players with positive scores participate.</p>}
      <ul className="scores" aria-label="Wager status">
        {final.statuses.map(entry => <li key={entry.name}>
          {entry.name} · {entry.submitted ? 'Wager saved' : 'Waiting'}
        </li>)}
      </ul>
      {host && <button className="gold" disabled={!connected} onClick={() => {
        if (missing === 0 || confirm('Start the clue? Missing wagers will be set to $0.'))
          send('finalStart')
      }}>Lock wagers and show clue</button>}
    </>}

    {phase === 'finalWrite' && <>
      <h2><Countdown remaining={final.remaining} /></h2>
      {personal && <ResponseForm personal={personal} connected={connected} send={send} />}
    </>}

    {phase === 'finalReady' && <>
      <h2>Responses locked</h2>
      {host && <button className="gold" disabled={!connected}
        onClick={() => send('finalReveal')}>Reveal first response</button>}
    </>}

    {reveal && <div className="panel final-reveal">
      <h2>{reveal.name}</h2>
      <div>{reveal.response || 'No response'}</div>
      {reveal.wager !== undefined ? <>
        <p>{reveal.correct ? 'Correct' : 'Incorrect'} · Wager {money(reveal.wager)}</p>
        <strong>New total {money(reveal.score)}</strong>
      </> : <p>Awaiting ruling</p>}
      {host && <fieldset className="actions" disabled={!connected}>
        {reveal.wager === undefined ? <>
          <button className="gold" disabled={!reveal.response}
            onClick={() => send('finalJudge', 'correct')}>Correct</button>
          <button onClick={() => send('finalJudge', 'incorrect')}>Incorrect</button>
        </> : <button className="gold" onClick={() => send('finalNext')}>
          {final.lastReveal ? 'Finish final round' : 'Reveal next response'}
        </button>}
      </fieldset>}
    </div>}

    {final.answer && <div className="answer">Expected answer · {final.answer}</div>}
    {host && Boolean(final.variants?.length) &&
      <div className="answer-variants">Also accept {final.variants?.join(' · ')}</div>}
  </main>
}
