/** The least contrast of a text in `part` with the ground that it stands on, and the background of `part` itself. */
export const contrastOf = part => part.evaluate(part => {
  const paint = document.createElement('canvas').getContext('2d', { willReadFrequently: true })
  const rgb = colour => { paint.clearRect(0, 0, 1, 1); paint.fillStyle = colour; paint.fillRect(0, 0, 1, 1); return [...paint.getImageData(0, 0, 1, 1).data] }
  const light = colour => rgb(colour).slice(0, 3).map(v => (v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4).reduce((all, v, i) => all + v * [0.2126, 0.7152, 0.0722][i], 0)
  const ground = item => { const { backgroundColor } = getComputedStyle(item); return rgb(backgroundColor)[3] || !item.parentElement ? backgroundColor : ground(item.parentElement) }
  const words = [...part.querySelectorAll('*')].filter(item => [...item.childNodes].some(node => node.nodeType === 3 && node.data.trim()))
  return { ground: rgb(getComputedStyle(part).backgroundColor), least: Math.min(...words.map(word => { const [a, b] = [light(getComputedStyle(word).color), light(ground(word))].sort((a, b) => b - a); return (a + 0.05) / (b + 0.05) })) }
})
