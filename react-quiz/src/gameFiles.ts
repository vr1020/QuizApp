import type { GameContent } from './useLobby'

async function checkResponse(response: Response) {
  if (!response.ok) {
    throw new Error((await response.text()).trim() || 'The game file could not be opened.')
  }
}

export async function downloadGameFile(draft: GameContent, full: boolean, signal: AbortSignal) {
  const format = full ? 'full' : 'quick'
  const response = await fetch('/api/game-files/export', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      version: 1,
      format,
      boards: draft.boards.slice(0, full ? 2 : 1),
      final: full ? draft.final : undefined,
      tiebreakers: draft.tiebreakers,
    }),
    signal,
  })
  await checkResponse(response)

  const fileURL = URL.createObjectURL(await response.blob())
  const link = document.createElement('a')
  link.href = fileURL
  link.download = `quiz-night-${format}.quiznight.json`
  document.body.append(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(fileURL), 1000)
}

export async function loadGameFile(file: File) {
  if (file.size > 1024 * 1024) throw new Error('Choose a Quiz Night game file under 1 MB.')
  const response = await fetch('/api/game-files/import', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: file,
  })
  await checkResponse(response)
}
