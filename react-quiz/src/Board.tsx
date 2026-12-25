const rounds = [
  { name: 'Round one', values: [200, 400, 600, 800, 1000] },
  { name: 'Double', values: [400, 800, 1200, 1600, 2000] },
]

type Props = {
  double: boolean
  onSelect?: (double: boolean) => void
  connected: boolean
}

export default function Board({ double, onSelect, connected }: Props) {
  const round = rounds[double ? 1 : 0]
  return (
    <main>
      <p>★ &nbsp; Board preview &nbsp; ★</p>
      <h1>Quiz Night</h1>
      {onSelect && <div role="group" aria-label="Preview round">
        {rounds.map(option => (
          <button key={option.name} aria-pressed={option === round}
            disabled={!connected} onClick={() => onSelect(option === rounds[1])}>{option.name}</button>
        ))}
      </div>}
      <section aria-label={round.name}>
        {['History', 'Music', 'Science', 'Movies', 'Sports', 'Places'].map(category => (
          <div key={category}>
            <h2>{category}</h2>
            {round.values.map(value => <span key={value}>${value}</span>)}
          </div>
        ))}
      </section>
    </main>
  )
}
