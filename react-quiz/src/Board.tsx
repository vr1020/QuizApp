import { useEffect, useRef, useState } from 'react'
import type { Lobby } from './useLobby'

type Props = {
  room: Lobby
  host: boolean
  connected: boolean
  send: (action: string, value?: string) => void
}

function money(score: number) {
  return (score < 0 ? '−$' : '$') + Math.abs(score)
}

function Countdown({ remaining, timeout }: { remaining: number; timeout: () => void }) {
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
        if (!sounded.current) timeout()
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
  const standings = [...room.players].sort((a, b) => b.score - a.score)
  const first = !used.some(Boolean)
  const message = phase === 'open' ? 'Buzz now!' :
    phase === 'answering' ? respondent + ' is answering' :
    result ? respondent + (result === 'correct' ? ' got it right!' : ' missed') :
    phase === 'reading' ? 'Wait for the host' : ''
  const timer = phase === 'answering' &&
    <Countdown key={game.turn} remaining={game.remaining} timeout={() => tone(280)} />

  if (me && !finished) return (
    <main className="phone">
      <p>{me.name} · {money(me.score)}</p>
      <h2>{phase === 'board' ? control + ' picks next' : 'Capitals · ' + money(game.value)}</h2>
      <button className="buzzer" disabled={!connected || !room.canBuzz}
        onClick={() => act('buzz')}>{room.canBuzz ? 'BUZZ!' : 'Locked'}</button>
      <div role="status">{phase === 'open' && !room.canBuzz ? 'Already answered' : message} {timer}</div>
      {room.answer && <h2>{room.answer}</h2>}
    </main>
  )

  return (
    <main className="game">
      {finished ? <>
        <p>Final scores</p>
        <h1>{standings.filter(p => p.score === standings[0].score).map(p => p.name).join(' & ')}</h1>
      </> : phase === 'board' ? <>
        <p>{control} picks next</p>
        <h1>Capitals</h1>
        {host && first && <div className="actions">
          <label>First pick <select disabled={!connected} value={control}
            onChange={e => act('choose', e.target.value)}>
            {room.players.map(p => <option key={p.name}>{p.name}</option>)}
          </select></label>
          {['first', 'double'].map(round =>
            <button key={round} aria-pressed={room.double === (round === 'double')}
              disabled={!connected} onClick={() => act('round', round)}>
              {round === 'first' ? 'Round one' : 'Double'}
            </button>)}
        </div>}
        <div className="tiles">
          {used.map((spent, i) =>
            <button key={i} disabled={!connected || !host || spent} className={spent ? 'spent' : ''}
              onClick={() => act('pick', String(i))}>
              {spent ? '—' : money((i + 1) * (room.double ? 400 : 200))}
            </button>)}
        </div>
      </> : <>
        <p>Capitals · {money(game.value)}</p>
        <div className="clue">{game.text}</div>
        <h2 role="status">{message} {timer}</h2>
        {room.answer && <div className="answer">{phase === 'reveal' ? 'Answer' : 'Host answer'} · {room.answer}</div>}
        {host && <fieldset className="actions" disabled={!connected}>
          {phase === 'reading' && <button className="gold" onClick={() => act('open')}>
            {result ? 'Reopen buzzing' : 'Ready to buzz'}</button>}
          {(phase === 'reading' || phase === 'open') &&
            <button onClick={() => act('close')}>Reveal without scoring</button>}
          {phase === 'answering' && <>
            <button className="gold" onClick={() => act('correct')}>Correct +{money(game.value)}</button>
            <button onClick={() => act('incorrect')}>Incorrect −{money(game.value)}</button>
          </>}
          {phase === 'reveal' && <button className="gold" onClick={() => act('next')}>
            {used.filter(v => !v).length === 1 ? 'Final scores' : 'Back to board'}</button>}
        </fieldset>}
      </>}
      <div className="scores">
        {(finished ? standings : room.players).map(p =>
          <div key={p.name} className={p.name === respondent ? 'highlight' : ''}>
            {p.name}{!p.online && ' (offline)'} <b>{money(p.score)}</b>
          </div>)}
      </div>
      {host && !finished && <button onClick={() => setMuted(!muted)}>{muted ? 'Unmute' : 'Mute'}</button>}
    </main>
  )
}
