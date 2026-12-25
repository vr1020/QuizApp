import { useState } from 'react'
import Board from './Board'
import { useLobby, view } from './useLobby'

export default function App() {
  const { room, error, connected, send } = useLobby()
  const [name, setName] = useState('')
  const host = view === 'host'
  const me = room?.players.find(p => p.name === room.you)

  if (!room) return <main><h1>Quiz Night</h1>Connecting to the lobby…</main>
  const status = !connected ? 'Reconnecting…' : error
  if (view === 'player') return (
    <main className="phone">
      <h1>Quiz Night</h1>
      {me ? <>
        <h2>{me.name}</h2>
        <button className="buzzer" disabled={!connected || room.locked}
          onClick={() => send('test')}>{room.locked ? 'Wait' : 'Test buzzer'}</button>
        <div role="status">{room.locked ? 'Waiting for the host' :
          me.tested ? 'Buzzer verified ✓' : 'Tap to check your connection'}</div>
      </> : room.locked ? <h2>The roster is locked</h2> : (
        <form onSubmit={event => { event.preventDefault(); send('join', name) }}>
          <label htmlFor="name">Display name</label>
          <input id="name" autoComplete="off" value={name} maxLength={24}
            onChange={event => setName(event.target.value)} />
          <button className="gold" disabled={!connected || !name.trim()}>Join game</button>
        </form>
      )}
      <div role="alert">{status}</div>
    </main>
  )

  if (room.locked) return <>
    <Board />
    <footer>{status || 'Roster locked'} · {room.players.map(p => p.name).join(' · ')}</footer>
  </>

  return (
    <main className="lobby">
      <p>★ &nbsp; {host ? 'Host console' : 'Player lobby'} &nbsp; ★</p>
      <h1>Quiz Night</h1>
      <div className="columns">
        <div className="panel join">
          <h2>Scan to join</h2>
          {room.address ? <>
            <img src={'/qr.png?url=' + encodeURIComponent(room.address)} alt="Scan to join Quiz Night" />
            <div>On the same Wi-Fi, scan or visit</div>
            <strong>{room.address}</strong>
          </> : <div>Connect the laptop to Wi-Fi and restart Quiz Night to let phones join.</div>}
          {host && (room.addresses?.length ?? 0) > 1 &&
            <label>Network address <select value={room.address}
              disabled={!connected || room.players.length > 0}
              onChange={event => send('address', event.target.value)}>
              {room.addresses?.map(address => <option key={address}>{address}</option>)}
            </select></label>}
        </div>
        <div className="panel roster">
          <h2>Players · {room.players.length}</h2>
          {!room.players.length && <div className="empty">Waiting for players…</div>}
          <ul>{room.players.map(player =>
            <li key={player.name}>
              <b>{player.name}</b>
              <small>{!player.online ? 'Offline' : player.tested ? 'Tested ✓' : 'Joined'}</small>
              {host && <button aria-label={'Remove ' + player.name} disabled={!connected}
                onClick={() => send('remove', player.name)}>×</button>}
            </li>
          )}</ul>
        </div>
      </div>
      <div role="alert">{status}</div>
      {host && <nav>
        <a href="/?display" target="_blank" rel="noopener">Open TV display ↗</a>
        <button className="gold" disabled={!connected || !room.players.length}
          onClick={() => {
            if (confirm('Lock the roster and open the board preview? New players cannot join until you restart Quiz Night.')) send('start')
          }}>Start game</button>
      </nav>}
    </main>
  )
}
