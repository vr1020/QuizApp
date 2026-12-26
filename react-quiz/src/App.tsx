import { useState } from 'react'
import Board from './Board'
import Editor from './Editor'
import FinalScreen from './FinalScreen'
import { useLobby, view } from './useLobby'

export default function App() {
  const { room, error, connected, send } = useLobby()
  const [name, setName] = useState('')
  const laptop = view === 'host'
  const host = (laptop && !room?.paired) || Boolean(room?.remoteToken)
  const me = room?.players.find(p => p.name === room.you)

  if (!room) return <main><h1>Quiz Night</h1>Connecting to the lobby…</main>
  const status = !connected ? 'Reconnecting…' : error
  if (view === 'player' && !(me && room.game)) return (
    <main className="phone">
      <h1>Quiz Night</h1>
      {me ? <>
        <h2>{me.name}</h2>
        <button className="buzzer" disabled={!connected}
          onClick={() => send('test')}>Test buzzer</button>
        <div role="status">{me.tested ? 'Buzzer verified ✓' : 'Tap to check your connection'}</div>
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

  if (view === 'remote' && !room.remoteToken) return (
    <main className="phone">
      <h1>Quiz Night</h1>
      <h2>Remote disconnected</h2>
      <div role="alert">{status || 'Scan a new private pairing code on the laptop.'}</div>
    </main>
  )

  if (laptop && room.pairQR) return (
    <main className="lobby">
      <p>Private · Host only</p>
      <h1>Pair your phone</h1>
      <div className="join panel">
        <strong>Keep this code off the TV.</strong>
        <img src={room.pairQR} alt="Private host pairing code" />
        <div>Scan once within two minutes on the same Wi-Fi.</div>
        <div>The player screen will appear here when your phone connects.</div>
        <button disabled={!connected} onClick={() => send('cancel')}>Cancel pairing</button>
        <div role="alert">{status}</div>
      </div>
    </main>
  )

  if (room.draft) return <Editor initial={room.draft} full={room.full} send={send} authoringURL={room.authoringURL}
    connected={connected} status={status} />

  const pairing = laptop && (room.paired ?
    <button disabled={!connected} onClick={() => {
      if (confirm('Disconnect the phone and restore host controls here? Stop mirroring first.')) send('revoke')
    }}>{room.remoteOnline ? 'Phone connected' : 'Phone offline'} · Take over</button>
    : <button disabled={!connected || !room.address} onClick={() => {
      if (confirm('Stop sharing this screen before showing the private host QR code. Continue?')) send('invite')
    }}>Pair host phone</button>)

  if (room.locked) return <>
    {room.final ?
      <FinalScreen room={room} host={host} connected={connected} send={send} /> :
      <Board room={room} host={host} connected={connected} send={send} />}
    <div role="alert">{status}</div>
    {pairing}
  </>

  return (
    <main className="lobby">
      <p>★ &nbsp; {host ? 'Host console' : 'Player lobby'} &nbsp; ★</p>
      <h1>Quiz Night</h1>
      {host && <fieldset className="actions" disabled={!connected}>
        <button aria-pressed={!room.full} onClick={() => send('format', 'quick')}>Quick · 1 board</button>
        <button aria-pressed={room.full} onClick={() => send('format', 'full')}>Full · 2 boards</button>
        {laptop && <button onClick={() => send('edit')}>Edit boards</button>}
      </fieldset>}
      <div className={view === 'remote' ? 'remote' : 'columns'}>
        {view !== 'remote' && <div className="panel join">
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
        </div>}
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
      {(host || laptop) && <nav>
        {laptop && host && <a href="/?display" target="_blank" rel="noopener">Open TV display ↗</a>}
        {pairing}
        {host && <button className="gold" disabled={!connected || !room.players.length}
          onClick={() => {
            if (confirm('Lock the roster and start playing? New players cannot join until you restart Quiz Night.')) send('start')
          }}>Start game</button>}
      </nav>}
    </main>
  )
}
