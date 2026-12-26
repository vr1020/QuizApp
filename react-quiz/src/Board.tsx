import { useEffect, useRef, useState } from 'react'
import type { Lobby } from './useLobby'

type Props = {
  room: Lobby
  host: boolean
  connected: boolean
  send: (action: string, value?: string) => void
}

export function money(score: number) {
  return (score < 0 ? '−$' : '$') + Math.abs(score)
}

export function Countdown({ remaining, timeout }: { remaining: number; timeout?: () => void }) {
  const [seconds, setSeconds] = useState(Math.ceil(remaining / 1000))
  const deadline = useRef(Date.now() + remaining)
  const sounded = useRef(false)
  useEffect(() => {
    deadline.current = Math.min(deadline.current, Date.now() + remaining)
    const timer = window.setInterval(() => {
      const left = Math.ceil((deadline.current - Date.now()) / 1000)
      setSeconds(left)
      if (left <= 0) {
        clearInterval(timer)
        if (!sounded.current) timeout?.()
        sounded.current = true
      }
    }, 100)
    return () => clearInterval(timer)
  }, [remaining, timeout])
  return <strong>{seconds > 0 ? seconds + 's' : 'Time’s up'}</strong>
}

export default function Board({ room, connected, host, send }: Props) {
  const audio = useRef<AudioContext | null>(null)
  const [muted, setMuted] = useState(false)
  function tone(hz: number) {
    const ctx = audio.current
    if (!ctx || muted || !host) return
    const oscillator = ctx.createOscillator()
    const volume = ctx.createGain()
    oscillator.frequency.value = hz
    volume.gain.setValueAtTime(0.25, ctx.currentTime)
    volume.gain.exponentialRampToValueAtTime(0.001, ctx.currentTime + 0.55)
    oscillator.connect(volume).connect(ctx.destination)
    oscillator.start()
    oscillator.stop(ctx.currentTime + 0.55)
  }
  function act(action: string, value?: string) {
    if (host && !muted && window.AudioContext) {
      audio.current ??= new AudioContext()
      void audio.current.resume()
    }
    send(action, value)
  }

  const game = room.game!
  const { phase, control, respondent, result, used } = game
  useEffect(() => {
    if (phase === 'answering') tone(520)
    if (result) tone(result === 'correct' ? 880 : 165)
  }, [game.turn])

  const me = room.players.find(p => p.name === room.you)
  const finished = phase === 'finished'
  const tiebreak = Boolean(room.tiebreak)
  const standings = [...room.players].sort((a, b) => b.score - a.score)
  const first = !used.some(Boolean)
  const nextRound = room.full && !room.double
  const endLabel = nextRound ? 'Double Jeopardy' : room.full && room.players.some(p => p.score > 0)
    ? 'Final Jeopardy' : 'Final scores'
  const heading = tiebreak ? `Sudden death · Clue ${room.tiebreak} of 3` :
    game.category + (phase === 'wager' ? '' : ' · ' + money(game.value))
  const buzzStatus = tiebreak && !room.tiebreakEligible ? 'Only tied leaders can buzz' :
    phase === 'open' && !room.canBuzz ? 'Already answered' : ''
  const message = phase === 'wager' ? control + ' is wagering' : phase === 'open' ? 'Buzz now!' :
    phase === 'answering' ? respondent + ' is answering' :
    result ? respondent + (result === 'correct' ? ' got it right!' : ' missed') :
    phase === 'reading' ? 'Wait for the host' : ''
  const timer = phase === 'answering' &&
    <Countdown key={game.turn} remaining={game.remaining} timeout={() => tone(280)} />

  if (me && !finished) return (
    <main className="phone">
      <p>{me.name} · {money(me.score)}</p>
      <h2>{phase === 'board' ? control + ' picks next' : heading}</h2>
      {game.daily ? <>
        <p>Daily Double</p>
        {phase === 'wager' && room.maxWager ?
          <form onSubmit={e => {
            e.preventDefault()
            act('wager', String(new FormData(e.currentTarget).get('amount')))
          }}>
            <label htmlFor="amount">Wager $5 to {money(room.maxWager)}</label>
            <input name="amount" id="amount" type="number" inputMode="numeric"
              required min={5} max={room.maxWager} step={1} />
            <button className="gold" disabled={!connected}>Lock wager</button>
          </form> : <div role="status">{message} {timer}</div>}
      </> : <>
        <button className="buzzer" disabled={!connected || !room.canBuzz}
          onClick={() => act('buzz')}>{room.canBuzz ? 'BUZZ!' : 'Locked'}</button>
        <div role="status">{buzzStatus || message} {timer}</div>
      </>}
      {room.answer && <h2>{room.answer}</h2>}
    </main>
  )

  return (
    <main className="game">
      {finished ? <>
        <p>Final scores</p>
        <h1>{game.winner || standings.filter(p => p.score === standings[0].score).map(p => p.name).join(' & ')}</h1>
      </> : phase === 'board' ? <>
        <h2>{room.double ? 'Double Jeopardy' : 'Round one'} · {control} picks next</h2>
        {host && first && <label>First pick <select disabled={!connected} value={control}
          onChange={e => act('choose', e.target.value)}>
          {room.players.filter(p => !room.double || p.score === standings.at(-1)!.score)
            .map(p => <option key={p.name}>{p.name}</option>)}
        </select></label>}
        <div className="tiles">
          {game.categories.map((name, column) =>
            <div key={column}>
              <h3>{name}</h3>
              {used.slice(column * 5, column * 5 + 5).map((spent, row) => {
                const value = money((row + 1) * (room.double ? 400 : 200))
                return <button key={row} disabled={!connected || !host || spent}
                  className={spent ? 'spent' : ''} aria-label={name + ' ' + value}
                  onClick={() => act('pick', String(column * 5 + row))}>
                  {spent ? '—' : value}
                </button>
              })}
            </div>)}
        </div>
        {host && <button disabled={!connected} onClick={() => {
          if (confirm('Skip the remaining clues and advance to ' + endLabel + '?')) act('end')
        }}>End round early</button>}
      </> : <>
        <p>{game.daily && 'Daily Double · '}{heading}</p>
        {tiebreak && <p>Only tied leaders can buzz</p>}
        <div className="clue">{phase === 'wager' ? 'Daily Double' : game.text}</div>
        <h2 role="status">{message} {timer}</h2>
        {room.answer && <div className="answer">{phase === 'reveal' ? 'Answer' : 'Host answer'} · {room.answer}</div>}
        {host && Boolean(room.variants?.length) &&
          <div className="answer-variants">Also accept {room.variants?.join(' · ')}</div>}
        {host && <fieldset className="actions" disabled={!connected}>
          {phase === 'reading' && <button className="gold" onClick={() => act(game.daily ? 'dailyReady' : 'open')}>
            {game.daily ? 'Start answer timer' : result ? 'Reopen buzzing' : 'Ready to buzz'}</button>}
          {!game.daily && (phase === 'reading' || phase === 'open') &&
            <button onClick={() => act('close')}>Reveal without scoring</button>}
          {phase === 'answering' && <>
            <button className="gold" onClick={() => act('correct')}>
              {tiebreak ? 'Correct' : 'Correct +' + money(game.value)}
            </button>
            <button onClick={() => act('incorrect')}>
              {tiebreak ? 'Incorrect' : 'Incorrect −' + money(game.value)}
            </button>
          </>}
          {phase === 'reveal' && <button className="gold" onClick={() => act('next')}>
            {tiebreak ? (result === 'correct' || room.lastTiebreak ? 'Final scores' : 'Next tiebreaker') :
              used.filter(v => !v).length === 1 ? endLabel : 'Back to board'}</button>}
        </fieldset>}
      </>}
      <div className="scores">
        {(finished ? standings : room.players).map(p =>
          <div key={p.name} className={p.name === respondent ? 'highlight' : ''}>
            {p.name}{!p.online && ' (offline)'} <b>{money(p.score)}</b>
          </div>)}
      </div>
      {host && room.canUndo && <button disabled={!connected} onClick={() => act('undo')}>Undo last ruling</button>}
      {host && !tiebreak && (finished || phase === 'board' || phase === 'reveal') &&
        <details className="correction">
          <summary>Adjust a score</summary>
          <form onSubmit={e => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            act('adjust', JSON.stringify({ name: form.get('player'), delta: Number(form.get('delta')) }))
            e.currentTarget.reset()
          }}>
            <select name="player" aria-label="Player">
              {room.players.map(p => <option key={p.name}>{p.name}</option>)}
            </select>
            <label htmlFor="delta">Dollars to add or subtract</label>
            <input name="delta" id="delta" type="number" required step={1}
              min={-1000000} max={1000000} placeholder="e.g. -200 or 400" />
            <button disabled={!connected}>Apply adjustment</button>
          </form>
        </details>}
      {host && !finished && <button onClick={() => setMuted(!muted)}>{muted ? 'Unmute' : 'Mute'}</button>}
    </main>
  )
}
