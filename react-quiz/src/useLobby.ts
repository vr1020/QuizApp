import { useEffect, useRef, useState } from 'react'

export const view = location.search === '?display' ? 'display'
  : location.hostname === '127.0.0.1' && location.search !== '?player' ? 'host' : 'player'

type Player = { name: string; online: boolean; tested: boolean }
type Lobby = {
  players: Player[]
  address: string
  addresses?: string[]
  locked: boolean
  you?: string
  token?: string
  error?: string
}

export function useLobby() {
  const [room, setRoom] = useState<Lobby>()
  const [error, setError] = useState('')
  const [connected, setConnected] = useState(false)
  const socket = useRef<WebSocket | null>(null)

  useEffect(() => {
    let timer: number
    let token = view === 'player' ? localStorage.getItem('seat') : null
    function connect() {
      let awaitingResume = Boolean(token)
      const ws = new WebSocket(`ws://${location.host}/ws?view=${view}`)
      socket.current = ws
      ws.onopen = () => {
        if (token) ws.send(JSON.stringify({ action: 'resume', value: token }))
      }
      ws.onmessage = event => {
        if (ws !== socket.current) return
        const data: Lobby = JSON.parse(event.data)
        // Wait for the resume reply before showing the join form.
        if (awaitingResume && !data.you && !data.error) return
        awaitingResume = false
        if (data.error) setError(data.error)
        if (view === 'player') {
          if (token && !data.token && !data.error) setError('The host removed your seat.')
          token = data.token ?? null
          if (token) localStorage.setItem('seat', token)
          else localStorage.removeItem('seat')
        }
        setRoom(data)
        setConnected(true)
      }
      ws.onclose = () => {
        if (ws !== socket.current) return
        setConnected(false)
        timer = window.setTimeout(connect, 1500)
      }
    }
    connect()
    return () => {
      window.clearTimeout(timer)
      const ws = socket.current
      socket.current = null
      ws?.close()
    }
  }, [])

  function send(action: string, value = '') {
    setError('')
    if (socket.current?.readyState === WebSocket.OPEN)
      socket.current.send(JSON.stringify({ action, value }))
  }
  return { room, error, connected, send }
}
