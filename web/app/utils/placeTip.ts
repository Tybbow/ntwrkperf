/** Place une infobulle « popover » ouverte sous son bouton, ou au-dessus s'il n'y a la place que là, sans sortir de la fenêtre. */
export function placeTip(tip: HTMLElement, anchor: HTMLElement) {
  const b = anchor.getBoundingClientRect(), edge = 8
  const left = Math.max(edge, Math.min(b.left - 16, document.documentElement.clientWidth - tip.offsetWidth - edge))
  const above = window.innerHeight - b.bottom < tip.offsetHeight + edge && b.top > tip.offsetHeight + edge
  tip.style.left = `${left + window.scrollX}px`
  tip.style.top = `${(above ? b.top - tip.offsetHeight - 6 : b.bottom + 6) + window.scrollY}px`
}
