import type { Clue } from './useLobby'

export const defaultGeneratorURL = 'https://quiz-night-generator-752214441005.northamerica-northeast2.run.app'

export async function authoringPost<T>(path: 'config' | 'generate', body: object, signal?: AbortSignal): Promise<T> {
  const response = await fetch('/api/authoring/' + path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal,
  })
  if (!response.ok) throw new Error((await response.text()).trim() || 'Generation request failed.')
  if (response.status === 204) return undefined as T
  return response.json() as Promise<T>
}

type Settings = { difficulty: string; instructions: string; verifyOnline?: boolean }
type Generation = { kind: 'categories' | 'clues'; count: number; category?: string; values?: number[] }
export type GenerationTarget = 'first' | 'double' | 'final' | 'tiebreakers'

const targets: Record<GenerationTarget, string> = {
  first: 'Round one. Use the selected difficulty and build toward harder clues within each category.',
  double: 'Double Jeopardy. Use more challenging material than round one at the selected difficulty.',
  final: 'Final Jeopardy. Use a category suited to one substantial clue with a clear answer.',
  tiebreakers: 'Sudden-death tiebreakers. Use standalone clues with short, unambiguous spoken answers.',
}

const normalized = (text: string) => text.trim().replace(/\s+/g, ' ').toLowerCase()

export async function generate(
  request: Generation, settings: Settings, target: GenerationTarget, exclude: string[], signal: AbortSignal,
) {
  const unique = [...new Set(exclude.filter(text => text.trim()))]
  const preferences = settings.instructions.trim()
  const { values: clueValues, ...task } = request
  const body = {
    ...task,
    ...(request.kind === 'clues' && settings.verifyOnline ? { verifyOnline: true } : {}),
    difficulty: settings.difficulty,
    instructions: [
      'Generation target: ' + targets[target],
      clueValues?.length && 'Match these clue values in order: ' + clueValues.map(value => '$' + value).join(', ') + '.',
      preferences && 'Follow these game-wide host instructions in this request too:\n' + preferences,
    ].filter(Boolean).join('\n\n'),
    exclude: unique.slice(-70),
  }
  const encoder = new TextEncoder()
  while (body.exclude.length && encoder.encode(JSON.stringify(body)).length > 44 * 1024) {
    body.exclude.shift()
  }
  const result = await authoringPost<{ categories?: string[]; clues?: Clue[]; sources?: string[] }>('generate', body, signal)
  const values = request.kind === 'categories' ? result.categories : result.clues?.map(clue => clue.text)
  const used = new Set(unique.map(normalized))
  if (!values || values.length !== request.count || values.some(value => used.has(normalized(value)))) {
    throw new Error('The generator returned repeated or incomplete content. Try again.')
  }
  return result
}
