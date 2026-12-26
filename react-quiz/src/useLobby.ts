import { useEffect, useRef, useState } from 'react'
import type { SoundCue } from './displaySound'

export const view = location.search === '?display' ? 'display'
  : location.search === '?remote' ? 'remote'
  : location.hostname === '127.0.0.1' && location.search !== '?player' ? 'host' : 'player'

type Player = { name: string; online: boolean; tested: boolean; score: number }
export type Clue = { text: string; answer: string; variants?: string[] }
export type Category = { name: string; clues: Clue[] }
export type GameContent = {
  boards: Category[][]
  final: { category: string; clue: Clue }
  tiebreakers: Clue[]
}
export type Lobby = {
  recovered?: boolean
  recoveryWarning?: string
  sound?: SoundCue
  authoringURL?: string
  variants?: string[]
  tiebreak?: number
  tiebreakEligible?: boolean
  lastTiebreak?: boolean
  final?: {
    category: string
    clue?: string
    answer?: string
    variants?: string[]
    remaining: number
    statuses: { name: string; submitted: boolean }[]
    personal?: { maxWager: number; wager: number; wagered: boolean; response: string }
    reveal?: { name: string; response: string; wager?: number; correct: boolean; score: number }
    lastReveal: boolean
  }
  draft?: GameContent
  full: boolean
  canUndo: boolean
  maxWager?: number
  game?: {
    phase: 'board' | 'wager' | 'reading' | 'open' | 'answering' | 'reveal' | 'finished'
      | 'finalWager' | 'finalWrite' | 'finalReady' | 'finalReveal'
    categories: string[]
    category: string
    daily: boolean
    control: string
    turn: string
    text: string
    value: number
    used: boolean[]
    respondent: string
    result: string
    remaining: number
    winner?: string
  }
  canBuzz: boolean
  answer?: string
  players: Player[]
  address: string
  addresses?: string[]
  locked: boolean
  double: boolean
  pairQR?: string
  paired?: boolean
  remoteOnline?: boolean
  remoteToken?: string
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
    let invite = view === 'remote' ? location.hash.slice(1) : ''
    let remote = view === 'remote' ? localStorage.getItem('remote') : null
    if (invite) history.replaceState(null, '', location.pathname + location.search)
    function connect() {
      let awaitingResume = Boolean(token || invite || remote)
      let firstSnapshot = true
      let initialSound: string | undefined
      const ws = new WebSocket(`ws://${location.host}/ws?view=${view}`)
      socket.current = ws
      ws.onopen = () => {
        if (token) ws.send(JSON.stringify({ action: 'resume', value: token }))
        if (invite || remote) ws.send(JSON.stringify({
          action: invite ? 'pair' : 'restore', value: invite || remote
        }))
      }
      ws.onmessage = event => {
        if (ws !== socket.current) return
        const data: Lobby = JSON.parse(event.data)
        // Wait for the resume reply before showing the join form.
        if (awaitingResume && !data.you && !data.remoteToken && !data.error) return
        awaitingResume = false
        // A reconnect receives the most recent cue as history, not a new event.
        if (firstSnapshot) {
          initialSound = data.sound?.id
          firstSnapshot = false
        }
        if (data.sound?.id === initialSound) delete data.sound
        if (data.error) setError(data.error)
        if (view === 'remote') {
          invite = ''
          remote = data.remoteToken ?? null
          if (remote) localStorage.setItem('remote', remote)
          else localStorage.removeItem('remote')
        }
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
      socket.current.send(JSON.stringify({ action, value, turn: room?.game?.turn }))
  }
  return { room, error, connected, send }
}
