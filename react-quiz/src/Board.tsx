import { useState } from 'react'

const rounds = [
  { name: 'Round one', values: [200, 400, 600, 800, 1000] },
  { name: 'Double', values: [400, 800, 1200, 1600, 2000] },
]

export default function Board() {
  const [round, selectRound] = useState(rounds[0])
  return (
    <main>
      <p>★ &nbsp; Board preview &nbsp; ★</p>
      <h1>Quiz Night</h1>
      <div role="group" aria-label="Preview round">
        {rounds.map(option => (
          <button key={option.name} aria-pressed={option === round}
            onClick={() => selectRound(option)}>{option.name}</button>
        ))}
      </div>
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
