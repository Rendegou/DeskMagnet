// Genuine Kubai Icons (https://icons.kubai.design/) line SVG paths + DeskMagnet 3D die-cut SVG magnets.

export type KubaiIconName =
  | "settings"
  | "search"
  | "x"
  | "chevronRight"
  | "chevronLeft"
  | "chevronUp"
  | "chevronDown"
  | "arrowLeft"
  | "sun"
  | "moon"
  | "monitor"
  | "keyboard"
  | "globe"
  | "laptop"
  | "power"
  | "eye"
  | "eyeOff"
  | "pin"
  | "layers"
  | "sparkles"
  | "check"
  | "sliders"
  | "layoutGrid";

const KUBAI_PATHS: Record<KubaiIconName, string[]> = {
  settings: [
    "M9.191 5.218C9.063 5.271 8.933 5.146 8.981 5.016L9.716 3.034C9.819 2.758 9.954 2.394 10.237 2.197C10.52 2 10.909 2 11.203 2L12.797 2C13.091 2 13.48 2 13.763 2.197C14.046 2.394 14.181 2.758 14.284 3.034L15.019 5.016C15.067 5.146 14.937 5.271 14.809 5.218C14.681 5.165 14.678 4.985 14.804 4.927L16.725 4.045C16.992 3.923 17.346 3.761 17.685 3.822C18.025 3.883 18.3 4.157 18.507 4.365L19.635 5.493C19.843 5.7 20.117 5.975 20.178 6.315C20.239 6.654 20.077 7.008 19.955 7.275L19.073 9.196C19.015 9.322 18.835 9.319 18.782 9.191C18.729 9.063 18.854 8.933 18.984 8.981L20.966 9.716C21.242 9.819 21.606 9.954 21.803 10.237C22 10.52 22 10.909 22 11.203L22 12.797C22 13.091 22 13.48 21.803 13.763C21.606 14.046 21.242 14.181 20.966 14.284L18.984 15.019C18.854 15.067 18.729 14.937 18.782 14.809C18.835 14.681 19.015 14.678 19.073 14.804L19.955 16.725C20.077 16.992 20.239 17.346 20.178 17.685C20.117 18.025 19.843 18.3 19.635 18.507L18.507 19.635C18.3 19.843 18.025 20.117 17.685 20.178C17.346 20.239 16.992 20.077 16.725 19.955L14.804 19.073C14.678 19.015 14.681 18.835 14.809 18.782C14.937 18.729 15.067 18.854 15.019 18.984L14.284 20.966C14.181 21.242 14.046 21.606 13.763 21.803C13.48 22 13.091 22 12.797 22L11.203 22C10.909 22 10.52 22 10.237 21.803C9.954 21.606 9.819 21.242 9.716 20.966L8.981 18.984C8.933 18.854 9.063 18.729 9.191 18.782C9.319 18.835 9.322 19.015 9.196 19.073L7.275 19.955C7.008 20.077 6.654 20.239 6.315 20.178C5.975 20.117 5.7 19.843 5.493 19.635L4.365 18.507C4.157 18.3 3.883 18.025 3.822 17.685C3.761 17.346 3.923 16.992 4.045 16.725L4.927 14.804C4.985 14.678 5.165 14.681 5.218 14.809C5.271 14.937 5.146 15.067 5.016 15.019L3.034 14.284C2.758 14.181 2.394 14.046 2.197 13.763C2 13.48 2 13.091 2 12.797L2 11.203C2 10.909 2 10.52 2.197 10.237C2.394 9.954 2.758 9.819 3.034 9.716L5.016 8.981C5.146 8.933 5.271 9.063 5.218 9.191C5.165 9.319 4.985 9.322 4.927 9.196L4.045 7.275C3.923 7.008 3.761 6.654 3.822 6.315C3.883 5.975 4.157 5.7 4.365 5.493L5.493 4.365C5.7 4.157 5.975 3.883 6.315 3.822C6.654 3.761 7.008 3.923 7.275 4.045L9.196 4.927C9.322 4.985 9.319 5.165 9.191 5.218Z",
    "M9.125 12A2.875 2.875 0 1 1 14.875 12A2.875 2.875 0 1 1 9.125 12Z",
  ],
  search: [
    "M2.5 11A8.5 8.5 0 1 1 19.5 11A8.5 8.5 0 1 1 2.5 11Z",
    "M17.01 17.01L21 21",
  ],
  x: ["M4 4L20 20M20 4L4 20"],
  chevronRight: ["M8 20L16 12L8 4"],
  chevronLeft: ["M16 4L8 12L16 20"],
  chevronUp: ["M20 16L12 8L4 16"],
  chevronDown: ["M4 8L12 16L20 8"],
  arrowLeft: ["M21.7 12L3.7 12M9.2 17.5L3.7 12L9.2 6.5"],
  sun: [
    "M7.9 12A4.1 4.1 0 1 1 16.1 12A4.1 4.1 0 1 1 7.9 12Z",
    "M20.85 12L22 12M18.258 18.258L19.071 19.071M12 20.85L12 22M5.742 18.258L4.929 19.071M3.15 12L2 12M5.742 5.742L4.929 4.929M12 3.15L12 2M18.258 5.742L19.071 4.929",
  ],
  moon: ["M11.31 2.018A9.6 9.6 0 1 0 21.982 12.69A8.36 8.36 0 0 1 11.31 2.018Z"],
  monitor: [
    "M2 7.5C2 5.643 2 4.464 2.732 3.732C3.464 3 4.643 3 6.5 3L17.5 3C19.357 3 20.536 3 21.268 3.732C22 4.464 22 5.643 22 7.5L22 11.5C22 13.357 22 14.536 21.268 15.268C20.536 16 19.357 16 17.5 16L6.5 16C4.643 16 3.464 16 2.732 15.268C2 14.536 2 13.357 2 11.5Z",
    "M12 16L12 21M8 21L16 21",
  ],
  keyboard: [
    "M2 10.4C2 8.171 2 6.757 2.879 5.879C3.757 5 5.171 5 7.4 5L16.6 5C18.829 5 20.243 5 21.121 5.879C22 6.757 22 8.171 22 10.4L22 13.6C22 15.829 22 17.243 21.121 18.121C20.243 19 18.829 19 16.6 19L7.4 19C5.171 19 3.757 19 2.879 18.121C2 17.243 2 15.829 2 13.6Z",
    "M5 9A1 1 0 1 1 7 9A1 1 0 1 1 5 9Z",
    "M9 9A1 1 0 1 1 11 9A1 1 0 1 1 9 9Z",
    "M13 9A1 1 0 1 1 15 9A1 1 0 1 1 13 9Z",
    "M17 9A1 1 0 1 1 19 9A1 1 0 1 1 17 9Z",
    "M7 15L17 15",
  ],
  globe: [
    "M2 12A10 10 0 1 1 22 12A10 10 0 1 1 2 12Z",
    "M12 2A4.95 10 0 0 0 12 22",
    "M12 2A4.95 10 0 0 1 12 22",
    "M2.25 12L21.75 12",
  ],
  laptop: [
    "M4 8.5C4 6.643 4 5.464 4.732 4.732C5.464 4 6.643 4 8.5 4L15.5 4C17.357 4 18.536 4 19.268 4.732C20 5.464 20 6.643 20 8.5L20 11.5C20 13.357 20 14.536 19.268 15.268C18.536 16 17.357 16 15.5 16L8.5 16C6.643 16 5.464 16 4.732 15.268C4 14.536 4 13.357 4 11.5Z",
    "M2 20L22 20",
  ],
  power: ["M17.736 3.808A10 10 0 1 1 6.264 3.808", "M12 2.25L12 10.35"],
  eye: [
    "M2 12A10.522 10.522 0 0 1 22 12A10.522 10.522 0 0 1 2 12Z",
    "M9.75 12A2.25 2.25 0 1 1 14.25 12A2.25 2.25 0 1 1 9.75 12Z",
  ],
  eyeOff: [
    "M2 12A10.522 10.522 0 0 1 22 12A10.522 10.522 0 0 1 2 12Z",
    "M13.591 13.591A2.25 2.25 0 0 1 10.409 10.409",
    "M4.207 4.207L19.793 19.793",
  ],
  pin: [
    "M12 17L12 22",
    "M7 4.25C7 3.321 7 2.732 7.366 2.366C7.732 2 8.321 2 9.25 2L14.75 2C15.679 2 16.268 2 16.634 2.366C17 2.732 17 3.321 17 4.25L17 5.65C17 6.207 17 6.561 16.78 6.78C16.561 7 16.207 7 15.65 7L15 7L15 11L19.429 14.543C19.524 14.619 19.763 14.811 19.882 15.057C20 15.303 20 15.61 20 15.732C20 15.943 20 16.414 19.707 16.707C19.414 17 18.943 17 18.732 17L5.268 17C5.057 17 4.586 17 4.293 16.707C4 16.414 4 15.943 4 15.732C4 15.61 4 15.303 4.118 15.057C4.237 14.811 4.476 14.619 4.571 14.543L9 11L9 7L8.35 7C7.793 7 7.439 7 7.22 6.78C7 6.561 7 6.207 7 5.65Z",
  ],
  layers: [
    "M3 17.04L12 20.82L21 17.04",
    "M3 12.44L12 16.22L21 12.44",
    "M6.265 9.211C4.308 8.389 3.423 8.018 3.423 7.22C3.423 6.422 4.308 6.051 6.265 5.229L10.954 3.259C11.386 3.078 11.698 2.947 12 2.947C12.302 2.947 12.614 3.078 13.046 3.259L17.735 5.229C19.692 6.051 20.577 6.422 20.577 7.22C20.577 8.018 19.692 8.389 17.735 9.211L13.046 11.181C12.614 11.362 12.302 11.493 12 11.493C11.698 11.493 11.386 11.362 10.954 11.181Z",
  ],
  sparkles: [
    "M9.344 7.244C9.986 5.021 10.223 4.2 10.9 4.2C11.577 4.2 11.814 5.021 12.456 7.244L13.282 10.103C13.339 10.3 13.379 10.439 13.47 10.53C13.561 10.621 13.7 10.661 13.897 10.718L16.756 11.544C18.979 12.186 19.8 12.423 19.8 13.1C19.8 13.777 18.979 14.014 16.756 14.656L13.897 15.482C13.7 15.539 13.561 15.579 13.47 15.67C13.379 15.761 13.339 15.9 13.282 16.097L12.456 18.956C11.814 21.179 11.577 22 10.9 22C10.223 22 9.986 21.179 9.344 18.956L8.518 16.097C8.461 15.9 8.421 15.761 8.33 15.67C8.239 15.579 8.1 15.539 7.903 15.482L5.044 14.656C2.821 14.014 2 13.777 2 13.1C2 12.423 2.821 12.186 5.044 11.544L7.903 10.718C8.1 10.661 8.239 10.621 8.33 10.53C8.421 10.439 8.461 10.3 8.518 10.103Z",
    "M19.098 2.104C19.347 1.307 19.442 1 19.7 1C19.958 1 20.053 1.307 20.302 2.104L20.624 3.139C20.647 3.214 20.663 3.267 20.698 3.302C20.733 3.337 20.786 3.353 20.861 3.376L21.896 3.698C22.693 3.947 23 4.042 23 4.3C23 4.558 22.693 4.653 21.896 4.902L20.861 5.224C20.786 5.247 20.733 5.263 20.698 5.298C20.663 5.333 20.647 5.386 20.624 5.461L20.302 6.496C20.053 7.293 19.958 7.6 19.7 7.6C19.442 7.6 19.347 7.293 19.098 6.496L18.776 5.461C18.753 5.386 18.737 5.333 18.702 5.298C18.667 5.263 18.614 5.247 18.539 5.224L17.504 4.902C16.707 4.653 16.4 4.558 16.4 4.3C16.4 4.042 16.707 3.947 17.504 3.698L18.539 3.376C18.614 3.353 18.667 3.337 18.702 3.302C18.737 3.267 18.753 3.214 18.776 3.139Z",
  ],
  check: ["M2.991 11.784L9.316 18.11L20.991 5.29"],
  sliders: [
    "M3 6L21 6",
    "M3 18L21 18",
    "M13.5 6A3 3 0 1 1 19.5 6A3 3 0 1 1 13.5 6Z",
    "M4.5 18A3 3 0 1 1 10.5 18A3 3 0 1 1 4.5 18Z",
  ],
  layoutGrid: [
    "M3 5.25C3 4.321 3 3.732 3.366 3.366C3.732 3 4.321 3 5.25 3L7.75 3C8.679 3 9.268 3 9.634 3.366C10 3.732 10 4.321 10 5.25L10 7.75C10 8.679 10 9.268 9.634 9.634C9.268 10 8.679 10 7.75 10L5.25 10C4.321 10 3.732 10 3.366 9.634C3 9.268 3 8.679 3 7.75Z",
    "M14 5.25C14 4.321 14 3.732 14.366 3.366C14.732 3 15.321 3 16.25 3L18.75 3C19.679 3 20.268 3 20.634 3.366C21 3.732 21 4.321 21 5.25L21 7.75C21 8.679 21 9.268 20.634 9.634C20.268 10 19.679 10 18.75 10L16.25 10C15.321 10 14.732 10 14.366 9.634C14 9.268 14 8.679 14 7.75Z",
    "M3 16.25C3 15.321 3 14.732 3.366 14.366C3.732 14 4.321 14 5.25 14L7.75 14C8.679 14 9.268 14 9.634 14.366C10 14.732 10 15.321 10 16.25L10 18.75C10 19.679 10 20.268 9.634 20.634C9.268 21 8.679 21 7.75 21L5.25 21C4.321 21 3.732 21 3.366 20.634C3 20.268 3 19.679 3 18.75Z",
    "M14 16.25C14 15.321 14 14.732 14.366 14.366C14.732 14 15.321 14 16.25 14L18.75 14C19.679 14 20.268 14 20.634 14.366C21 14.732 21 15.321 21 16.25L21 18.75C21 19.679 21 20.268 20.634 20.634C20.268 21 19.679 21 18.75 21L16.25 21C15.321 21 14.732 21 14.366 20.634C14 20.268 14 19.679 14 18.75Z",
  ],
};

export function kubaiIcon(name: KubaiIconName, size = 16, cls = ""): string {
  const paths = KUBAI_PATHS[name]
    .map((d, i) => `<path class="kb-p-${i}" d="${d}" />`)
    .join("");
  return `<svg class="kb-icon kb-${name}${cls ? " " + cls : ""}" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${paths}</svg>`;
}

export function wrapMagnet(inner: string, size = 56): string {
  return `<svg width="${size}" height="${size}" viewBox="0 0 56 56" fill="none" style="overflow:visible;">
    <g filter="url(#magnet-diecut)">${inner}</g>
  </svg>`;
}

const FOLDER_STAMPS: Record<string, string> = {
  star: `<polygon points="28,27 29.8,31 34,31.4 30.8,34 31.8,38 28,35.8 24.2,38 25.2,34 22,31.4 26.2,31" fill="#FFFFFF"/>`,
  doc: `<rect x="23" y="27" width="10" height="11" rx="2" fill="#FFFFFF"/><line x1="25" y1="30.5" x2="31" y2="30.5" stroke="#2563EB" stroke-width="1.6"/><line x1="25" y1="34" x2="29" y2="34" stroke="#2563EB" stroke-width="1.6"/>`,
  hex: `<polygon points="28,26 34,29.5 34,36 28,39.5 22,36 22,29.5" fill="#FFFFFF"/>`,
  code: `<path d="M25 28L21 32.5L25 37M31 28L35 32.5L31 37" stroke="#FFFFFF" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>`,
  clip: `<path d="M24 34L31 27C32.4 25.6 34.6 27.8 33.2 29.2L26.2 36.2C24.2 38.2 21.2 35.2 23.2 33.2L29.5 26.9" stroke="#FFFFFF" stroke-width="2.1" stroke-linecap="round" fill="none"/>`,
  book: `<path d="M21 28H27V37H21V28ZM29 28H35V37H29V28Z" fill="#FFFFFF"/>`,
  layers: `<polygon points="28,26 35,29.5 28,33 21,29.5" fill="#FFFFFF"/><path d="M21 34L28 37.5L35 34" stroke="#FFFFFF" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/>`,
  spark: `<path d="M28 26L29.8 30.6L34.5 32.5L29.8 34.4L28 39L26.2 34.4L21.5 32.5L26.2 30.6Z" fill="#FFFFFF"/>`,
};

export function makeFolderMagnet(
  color: string,
  darkColor: string,
  stampOrBadge = "star",
  size = 34,
  badge?: string
): string {
  let centerMarkup = "";
  const effectiveBadge = (badge ?? "").trim();
  if (effectiveBadge) {
    const safe = effectiveBadge.replace(/[<>&"]/g, "");
    const chars = Array.from(safe);
    const isEmoji = /[\p{Extended_Pictographic}]/u.test(safe);
    if (isEmoji) {
      centerMarkup = `<text x="28" y="39" text-anchor="middle" font-size="17" fill="#FFFFFF" font-family="Segoe UI Emoji, Apple Color Emoji, Noto Color Emoji, sans-serif">${safe}</text>`;
    } else {
      const fs = chars.length <= 1 ? 14 : chars.length === 2 ? 12.5 : 10.5;
      centerMarkup = `<text x="28" y="37" text-anchor="middle" font-size="${fs}" font-weight="800" fill="#FFFFFF" letter-spacing="-0.02em">${safe}</text>`;
    }
  } else {
    centerMarkup = FOLDER_STAMPS[stampOrBadge] ?? FOLDER_STAMPS.star;
  }

  return wrapMagnet(
    `
    <path d="M8 16C8 13.8 9.8 12 12 12H23.2C24.5 12 25.7 12.6 26.4 13.7L28.4 16.5H44C46.2 16.5 48 18.3 48 20.5V41C48 43.2 46.2 45 44 45H12C9.8 45 8 43.2 8 41V16Z" fill="${darkColor}"/>
    <rect x="8" y="20" width="40" height="25" rx="5" fill="${color}"/>
    <rect x="13" y="23.5" width="14" height="2.4" rx="1.2" fill="#FFFFFF" opacity="0.35"/>
    ${centerMarkup}
  `,
    size
  );
}

export function makeFileMagnet(
  bg: string,
  badgeText: string,
  accent = "#FFFFFF",
  size = 54
): string {
  const safeBadge = (badgeText || "FILE").slice(0, 4).replace(/[<>&"]/g, "");
  return wrapMagnet(
    `
    <path d="M13 8H33L43 18V45C43 47.2 41.2 49 39 49H17C14.8 49 13 47.2 13 45V8Z" fill="${bg}"/>
    <path d="M33 8V16C33 17.1 33.9 18 35 18H43L33 8Z" fill="#000000" opacity="0.16"/>
    <rect x="17" y="25" width="22" height="14" rx="4" fill="#FFFFFF" opacity="0.22"/>
    <text x="28" y="35.2" text-anchor="middle" font-size="9.5" font-weight="800" font-family="ui-monospace,Consolas,monospace" fill="${accent}">${safeBadge}</text>
  `,
    size
  );
}

/**
 * Renders a GPU-accelerated pre-baked 3D die-cut fridge-magnet PNG (baked once in Go
 * and served over parallel HTTP/1.1 keep-alive — zero live SVG feMorphology filter cost!).
 */
export function makeNativeMagnetIcon(
  iconUrl: string,
  style: "magnet" | "native",
  theme: "light" | "dark",
  size = 60
): string {
  const sep = iconUrl.includes("?") ? "&" : "?";
  const fullUrl = `${iconUrl}${sep}style=${style}&theme=${theme}`.replace(/"/g, "&quot;");
  if (style === "native") {
    return `<img class="native-icon-img is-loading" src="${fullUrl}" width="${size - 12}" height="${size - 12}" alt="" draggable="false" decoding="async" onload="this.classList.remove('is-loading')" />`;
  }
  return `<img class="magnet-baked-img is-loading" src="${fullUrl}" width="${size}" height="${size}" alt="" draggable="false" decoding="async" onload="this.classList.remove('is-loading')" />`;
}

export const HOME_ICON = wrapMagnet(
  `
  <rect x="10" y="10" width="16" height="16" rx="5" fill="#EF6461"/>
  <rect x="30" y="10" width="16" height="16" rx="5" fill="#3B82F6"/>
  <rect x="10" y="30" width="16" height="16" rx="5" fill="#F59E0B"/>
  <rect x="30" y="30" width="16" height="16" rx="5" fill="#10B981"/>
`,
  32
);

export const SYS_ICONS = {
  pc: wrapMagnet(
    `
    <rect x="9" y="10" width="38" height="27" rx="6" fill="#3B82F6"/>
    <rect x="13" y="14" width="30" height="19" rx="3" fill="#DBEAFE"/>
    <circle class="pc-dot" cx="38" cy="29" r="2.2" fill="#2563EB"/>
    <rect x="16" y="18" width="12" height="3" rx="1.5" fill="#93C5FD"/>
    <rect x="23" y="37" width="10" height="5" rx="1.5" fill="#64748B"/>
    <rect x="16" y="42" width="24" height="4" rx="2" fill="#475569"/>
  `,
    32
  ),
  explorer: wrapMagnet(
    `
    <path d="M8 16C8 13.8 9.8 12 12 12H23L27 16.5H44C46.2 16.5 48 18.3 48 20.5V41C48 43.2 46.2 45 44 45H12C9.8 45 8 43.2 8 41V16Z" fill="#D97706"/>
    <g class="folder-flap">
      <rect x="8" y="20" width="40" height="25" rx="5" fill="#FBBF24"/>
      <rect x="19" y="27" width="18" height="5" rx="2.5" fill="#FEF3C7"/>
    </g>
  `,
    32
  ),
  recycle: wrapMagnet(
    `
    <g class="bin-lid">
      <rect x="12" y="12" width="32" height="5" rx="2.5" fill="#60A5FA"/>
      <rect x="22" y="8" width="12" height="4.5" rx="2" fill="#3B82F6"/>
    </g>
    <path d="M15 19H41L38.5 44C38.3 46.2 36.5 48 34.3 48H21.7C19.5 48 17.7 46.2 17.5 44L15 19Z" fill="#EFF6FF"/>
    <path d="M15 19H41L40.4 24H15.6L15 19Z" fill="#BFDBFE"/>
    <path d="M28 27L32 34H24L28 27Z" stroke="#2563EB" stroke-width="2.2" stroke-linejoin="round" fill="none"/>
    <circle cx="28" cy="36" r="2" fill="#3B82F6"/>
  `,
    32
  ),
  settings: wrapMagnet(
    `
    <g class="gear-rotor">
      <rect x="23" y="9" width="10" height="38" rx="4" fill="#64748B"/>
      <rect x="23" y="9" width="10" height="38" rx="4" transform="rotate(60 28 28)" fill="#64748B"/>
      <rect x="23" y="9" width="10" height="38" rx="4" transform="rotate(120 28 28)" fill="#64748B"/>
      <circle cx="28" cy="28" r="14.5" fill="#475569"/>
      <circle cx="28" cy="28" r="9.5" fill="#E2E8F0"/>
      <circle cx="28" cy="28" r="5" fill="#3B82F6"/>
    </g>
  `,
    32
  ),
};
