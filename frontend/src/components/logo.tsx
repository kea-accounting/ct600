const RED = '#c7151d'
const RED_BRIGHT = '#ed3032'
const RED_LIGHT = '#f1393b'
const RED_DEEP = '#a51419'
const RED_DARK = '#a01219'
const RED_WARM = '#e01e23'
const GRAY = '#7c7c7d'
const GRAY_LIGHT = '#a0a0a2'
const GRAY_DARK = '#797a7b'
const WHITE = '#ffffff'

/**
 * The Kea parrot mark — a low-poly head study in the brand reds and grays.
 * Facets share vertices so the mark tiles with no gaps. `mono` renders a
 * single-color silhouette (via currentColor) for watermarks.
 */
export function KeaLogo({ className, mono = false }: { className?: string; mono?: boolean }) {
  const c = mono
    ? { RED: 'currentColor', RED_BRIGHT: 'currentColor', RED_LIGHT: 'currentColor', RED_DEEP: 'currentColor', RED_DARK: 'currentColor', RED_WARM: 'currentColor', GRAY: 'currentColor', GRAY_LIGHT: 'currentColor', GRAY_DARK: 'currentColor', WHITE: 'currentColor' }
    : { RED, RED_BRIGHT, RED_LIGHT, RED_DEEP, RED_DARK, RED_WARM, GRAY, GRAY_LIGHT, GRAY_DARK, WHITE }
  return (
    <svg viewBox="0 0 842 961" className={className} aria-hidden="true">
      <polygon fill={c.GRAY_LIGHT} points="245,700 15,732 160,808 258,748" />
      <polygon fill={c.GRAY} points="230,718 165,812 300,885 345,765 262,730" />
      <polygon fill={c.GRAY_DARK} points="350,770 310,890 420,950 470,915 500,868 430,800" />
      <polygon fill={c.RED} points="410,14 268,226 462,142" />
      <polygon fill={c.RED_BRIGHT} points="410,14 462,142 660,110" />
      <polygon fill={c.RED} points="462,142 531,170 548,177 655,219 697,171 660,110" />
      <polygon fill={c.RED} points="268,226 131,148 34,538 262,412" />
      <polygon fill={c.RED_WARM} points="34,538 25,556 92,556 262,412" />
      <polygon fill={c.RED_LIGHT} points="655,219 762,315 808,300 697,171" />
      <polygon fill={c.RED} points="655,219 588,326 724,502 787,474 798,462 762,315" />
      <polygon fill={c.RED_DEEP} points="787,474 750,690 825,505 798,462" />
      <polygon fill={c.RED_DARK} points="588,326 724,502 620,560 455,535 525,435 565,395" />
      <polygon fill={c.RED_WARM} points="262,412 350,535 490,700 460,800 311,695 265,650" />
      <polygon fill={c.RED} points="350,535 455,535 620,560 600,742 518,838 460,800 490,700" />
      <polygon fill={c.WHITE} points="268,226 462,142 531,170 548,177 655,219 588,326 565,395 525,435 455,535 350,535 262,412" />
      <polygon fill={c.RED} points="458,212 504,238 504,290 458,316 412,290 412,238" />
    </svg>
  )
}
