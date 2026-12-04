/**
 * A word that changes in place every two seconds (CSS only, `.sq-rotator` in globals.css). Screen readers, reduced
 * motion and no-JS readers get the whole list as text; the animated stack is hidden from them.
 */
export function Rotator({ words }: { words: string[] }) {
  return (
    <span className="sq-rotator font-semibold text-brand" style={{ '--n': words.length } as React.CSSProperties}>
      <span className="sr-only">{words.join(', ')}</span>
      <span aria-hidden className="sq-rotator-window">
        <span className="sq-rotator-stack">
          {[...words, words[0]].map((w, i) => (
            <span key={`${w}-${i}`}>{w}</span>
          ))}
        </span>
      </span>
    </span>
  )
}
