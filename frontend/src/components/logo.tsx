const RED = "#c7151d";
const RED_BRIGHT = "#ed3032";
const RED_LIGHT = "#f1393b";
const RED_GLOW = "#e92729";
const RED_WARM = "#e01e23";
const RED_DEEP = "#a51419";
const RED_DARK = "#a01219";
const RED_INK = "#c41111";
const RED_FLARE = "#dd1616";
const RED_CLAY = "#9f3636";
const GRAY = "#7c7c7d";
const GRAY_LIGHT = "#a0a0a2";
const GRAY_DARK = "#797a7b";
const WHITE = "#ffffff";

const COLORS = {
  RED,
  RED_BRIGHT,
  RED_LIGHT,
  RED_GLOW,
  RED_WARM,
  RED_DEEP,
  RED_DARK,
  RED_INK,
  RED_FLARE,
  RED_CLAY,
  GRAY,
  GRAY_LIGHT,
  GRAY_DARK,
  WHITE,
};

/**
 * The Kea parrot mark — a low-poly head study in the brand reds and grays.
 * Facets share vertices so the mark tiles with no gaps. `mono` renders a
 * single-color silhouette (via currentColor) for watermarks, with the white
 * face punched out and the eye left as a highlight inside it.
 */
export function KeaLogo({
  className,
  mono = false,
}: {
  className?: string;
  mono?: boolean;
}) {
  const c = Object.fromEntries(
    Object.entries(COLORS).map(([k, v]) => [
      k,
      mono ? (k === "WHITE" ? "none" : "currentColor") : v,
    ]),
  );
  return (
    <svg viewBox="0 0 842 961" className={className} aria-hidden="true">
      <polygon
        fill={c.GRAY_LIGHT}
        points="123.3,646.4 13.4,651.9 162.3,791.8 258.7,647.2"
      />
      <polygon
        fill={c.GRAY}
        points="252.4,649.3 157.2,787.7 314.9,887.6 301.3,814.5 287.4,732.4"
      />
      <polygon
        fill={c.GRAY_DARK}
        points="314.8,735.3 330.7,890.8 405.1,952.2 442.4,906.4 503.8,863.9 427.8,812.7"
      />
      <polygon fill={c.RED} points="409.8,14.3 267.9,226.2 462,142" />
      <polygon fill={c.RED_BRIGHT} points="409.8,14.3 462,142 660,110" />
      <polygon
        fill={c.RED}
        points="462,142 531,170 548,177 655,219 697,171 660,110"
      />
      <polygon fill={c.RED} points="267.9,226.2 131,148.1 34,538 262,412" />
      <polygon fill={c.RED_WARM} points="34,538 17.3,621.4 113.5,619 262,412" />
      <polygon fill={c.RED_LIGHT} points="655,219 761.8,315 808,300 697,171" />
      <polygon
        fill={c.RED}
        points="655,219 588,326 724,502 787,474 798,462 761.8,315"
      />
      <polygon fill={c.RED_DEEP} points="787,474 750,690 825,505.5 798,462" />
      <polygon
        fill={c.RED_DARK}
        points="581,345.1 714,506.7 620,560 455,535 525,435 565,395"
      />
      <polygon
        fill={c.RED_GLOW}
        points="262,412 350,535 490,700 460,800 328.6,715 258.9,619.3"
      />
      <polygon
        fill={c.RED}
        points="350,535 455,535 620,560 600,742 518,838 460,800 490,700"
      />
      <polygon
        fill={c.WHITE}
        points="267.9,226.2 462,142 531,170 548,177 655,219 588,326 565,395 525,435 455,535 350,535 262,412"
      />
      <polygon
        fill={c.RED}
        points="458,212 504,238 504,290 458,316 412,290 412,238"
      />
      <polygon
        fill={c.RED_INK}
        points="761.8,315 808,300 825,505.5 796.1,459.3"
      />
      <polygon fill={c.RED_FLARE} points="131,148.1 409.8,14.3 267.9,226.2" />
      <polygon fill={c.RED_CLAY} points="262,412 260.8,621.2 104.6,618.1" />
    </svg>
  );
}
