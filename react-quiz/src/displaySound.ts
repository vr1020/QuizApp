import { useEffect, useRef, useState } from 'react'

export type SoundCue = { id: string; kind: keyof typeof tones }

const tones = {
  buzz: [440],
  correct: [523, 659, 784],
  incorrect: [294, 196],
  timeout: [330, 330],
}

function play(context: AudioContext, kind: SoundCue['kind']) {
  if (context.state !== 'running') return
  tones[kind].forEach((frequency, index) => {
    const start = context.currentTime + index * 0.12
    const note = context.createOscillator()
    const volume = context.createGain()
    note.type = kind === 'buzz' ? 'triangle' : 'sine'
    note.frequency.value = frequency
    volume.gain.setValueAtTime(0.001, start)
    volume.gain.exponentialRampToValueAtTime(0.14, start + 0.015)
    volume.gain.exponentialRampToValueAtTime(0.001, start + 0.16)
    note.connect(volume).connect(context.destination)
    note.start(start)
    note.stop(start + 0.16)
  })
}

export function useDisplaySound(cue?: SoundCue) {
  const audio = useRef<AudioContext | null>(null)
  const lastPlayed = useRef<string | undefined>(undefined)
  const [enabled, setEnabled] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!cue || lastPlayed.current === cue.id) return
    lastPlayed.current = cue.id
    if (enabled && audio.current) play(audio.current, cue.kind)
  }, [cue, enabled])

  useEffect(() => () => {
    if (audio.current) {
      void audio.current.close()
      audio.current = null
    }
  }, [])

  async function toggle() {
    if (enabled) {
      setEnabled(false)
      return
    }
    setError('')
    try {
      const context = audio.current ??= new AudioContext()
      await context.resume()
      play(context, 'buzz')
      setEnabled(true)
    } catch {
      setError('Sound could not start. Allow audio in this browser and try again.')
    }
  }

  return { enabled, error, toggle }
}
