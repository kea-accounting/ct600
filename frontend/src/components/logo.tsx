const RED = '#c7151d'
const RED_LIGHT = '#f1393b'
const RED_MID = '#e72427'
const RED_DARK = '#a01219'
const GRAY = '#7c7c7d'
const GRAY_LIGHT = '#a0a0a2'
const GRAY_DARK = '#797a7b'

/**
 * The Kea parrot mark (low-poly head study). Full-color by default; `mono`
 * renders a single-color silhouette (via currentColor) for watermarks and
 * tinted backgrounds.
 */
export function KeaLogo({ className, mono = false }: { className?: string; mono?: boolean }) {
  const c = mono
    ? { RED: 'currentColor', RED_LIGHT: 'currentColor', RED_MID: 'currentColor', RED_DARK: 'currentColor', GRAY: 'currentColor', GRAY_LIGHT: 'currentColor', GRAY_DARK: 'currentColor' }
    : { RED, RED_LIGHT, RED_MID, RED_DARK, GRAY, GRAY_LIGHT, GRAY_DARK }
  return (
    <svg viewBox="0 0 842 961" className={className} aria-hidden="true">
      {/* shard */}
      <polygon fill={c.RED_MID} points="378,36 366,24 252,84 240,108 144,144 198,192 252,180 234,162 288,156 348,90" />
      {/* shard */}
      <polygon fill={c.RED_MID} points="804,312 780,330 762,312 786,336 768,342 780,414 798,408 786,372 804,324" />
      {/* shard */}
      <polygon fill={c.GRAY} points="30,696 54,696 54,714 228,684 36,690" />
      {/* shard */}
      <polygon fill={c.GRAY} points="228,708 216,750 204,738 174,780 186,786 162,798 198,804 192,816 216,828 252,786 294,846 264,858 348,906 360,912 360,876 342,840 324,846 336,816 318,828 330,804 306,744 270,750 264,726 234,732 246,720" />
      {/* shard */}
      <polygon fill={c.GRAY} points="396,816 372,834 396,900 444,870 396,822" />
      {/* shard */}
      <polygon fill={c.RED_DARK} points="780,480 726,504 750,504 732,540 744,672 774,486" />
      {/* shard */}
      <polygon fill={c.RED_DARK} points="360,534 420,654 420,624 438,636 426,660 522,834 468,528" />
      {/* shard */}
      <polygon fill={c.RED_DARK} points="30,576 54,654 240,654 60,654 192,654 216,636 96,558 48,558" />
      {/* shard */}
      <polygon fill={c.RED} points="396,12 270,222 456,144" />
      {/* shard */}
      <polygon fill={c.RED} points="666,102 468,144 654,216" />
      {/* shard */}
      <polygon fill={c.RED} points="132,150 36,540 264,234" />
      {/* shard */}
      <polygon fill={c.RED} points="408,252 426,300 474,306 504,270 480,222 432,222" />
      {/* shard */}
      <polygon fill={c.RED} points="654,222 588,324 726,504 786,474 744,678 828,510 786,468 762,318" />
      {/* shard */}
      <polygon fill={c.RED} points="264,414 96,558 252,654" />
      {/* shard */}
      <polygon fill={c.RED} points="348,534 264,660 522,834" />
      {/* shard */}
      <polygon fill={c.RED} points="486,612 522,846 600,762" />
      {/* shard */}
      <polygon fill={c.GRAY_LIGHT} points="240,684 12,720 156,798" />
      {/* shard */}
      <polygon fill={c.RED_LIGHT} points="654,216 762,312 816,300 696,168" />
      {/* shard */}
      <polygon fill={c.RED_DARK} points="720,504 672,474 642,522 468,522 552,582 654,564 702,522" />
      {/* shard */}
      <polygon fill={c.RED_MID} points="264,234 24,558 90,558 264,414" />
      {/* shard */}
      <polygon fill={c.RED_LIGHT} points="408,24 462,144 660,102 414,12" />
      {/* shard */}
      <polygon fill={c.RED_DARK} points="570,360 576,384 528,432 534,480 510,468 516,486 462,528 486,618 594,732 552,582 468,528 498,516 486,528 642,522 678,474 654,486 666,468 618,432 588,360 576,384" />
      {/* shard */}
      <polygon fill={c.RED_DARK} points="666,102 654,216 696,168 666,108" />
      {/* shard */}
      <polygon fill={c.RED_MID} points="330,120 288,156 234,162 252,180 198,192 246,222 234,198 282,198" />
      {/* shard */}
      <polygon fill={c.RED_MID} points="810,300 768,312 780,330 810,312 786,372 798,408 780,414 786,468 828,504 816,312" />
      {/* shard */}
      <polygon fill={c.RED_MID} points="270,420 258,642 348,528 270,432" />
      {/* shard */}
      <polygon fill={c.GRAY_DARK} points="228,714 246,738 264,726 264,756 306,744 318,774 300,720 234,702" />
      {/* shard */}
      <polygon fill={c.GRAY_DARK} points="348,756 372,774 360,792 390,786 366,810 396,804 372,834 402,816 444,858 438,882 420,882 426,858 408,846 384,858 396,888 384,864 408,858 396,894 414,948 516,876 504,888 498,864" />
      {/* shard */}
      <polygon fill={c.GRAY_DARK} points="174,804 360,906 276,864 294,846 258,780 216,828 198,804 186,816" />
    </svg>
  )
}
