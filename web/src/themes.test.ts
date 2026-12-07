/// <reference types="node" />
import { describe, expect, it, vi } from "vitest";
import { readFileSync } from "node:fs";

vi.mock("@/api/APIClient", () => ({ APIClient: {} }));

import {
  COLOR_THEMES,
  type ColorThemeId,
  type ResolvedTheme,
  type ThemeStyle,
  type ThemeSwatch,
} from "@/store/themeStore";

const readSource = (relativePath: string): string => readFileSync(new URL(relativePath, import.meta.url), "utf8");

const indexCss = readSource("./index.css");
const themesCss = readSource("./themes.css");
const indexHtml = readSource("../index.html");

type Tokens = Readonly<Record<string, string>>;

const blocksOf = (css: string): Map<string, Tokens> => {
  const blocks = new Map<string, Tokens>();
  for (const [, selector = "", body = ""] of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const declarations = [...body.matchAll(/--([\w-]+):\s*([^;]+);/g)].map(
      ([, name = "", value = ""]) => [name, value.trim()] as const,
    );
    blocks.set(selector.split(";").at(-1)?.trim() ?? "", Object.fromEntries(declarations));
  }
  return blocks;
};

const indexBlocks = blocksOf(indexCss);
const themeBlocks = blocksOf(themesCss);

const block = (blocks: Map<string, Tokens>, selector: string): Tokens => {
  const found = blocks.get(selector);
  if (!found) throw new Error(`No block for ${selector}`);
  return found;
};

const tokensFor = (id: ColorThemeId, mode: ResolvedTheme): Tokens => {
  const root = block(indexBlocks, ":root");
  const dark = block(indexBlocks, ".dark");
  if (id === "syncyomi") return mode === "light" ? root : { ...root, ...dark };
  const light = block(themeBlocks, `:root[data-theme="${id}"]`);
  if (mode === "light") return { ...root, ...light };
  return { ...root, ...dark, ...light, ...block(themeBlocks, `.dark[data-theme="${id}"]`) };
};

const channel = (hex: string, offset: number): number => {
  const value = Number.parseInt(hex.slice(offset, offset + 2), 16) / 255;
  return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
};

const luminance = (color: string): number => {
  const hex = /^#([0-9a-f]{6})$/i.exec(color)?.[1];
  if (!hex) throw new Error(`${color} is not a six-digit hex colour`);
  return 0.2126 * channel(hex, 0) + 0.7152 * channel(hex, 2) + 0.0722 * channel(hex, 4);
};

const contrast = (first: string, second: string): number => {
  const [darker, lighter] = [luminance(first), luminance(second)].sort((a, b) => a - b);
  return ((lighter ?? 0) + 0.05) / ((darker ?? 0) + 0.05);
};

const TEXT_TOKENS = ["foreground", "muted-foreground", "link"];
const TEXT_SURFACES = ["background", "card", "secondary", "sidebar"];

const PAIRS: readonly { foreground: string; background: string; minimum: number }[] = [
  ...TEXT_TOKENS.flatMap((foreground) =>
    TEXT_SURFACES.map((background) => ({ foreground, background, minimum: 4.5 })),
  ),
  { foreground: "primary-foreground", background: "primary", minimum: 4.5 },
  { foreground: "input", background: "background", minimum: 3 },
  { foreground: "input", background: "card", minimum: 3 },
];

const SWATCH_TOKENS = {
  background: "background",
  sidebar: "sidebar",
  card: "card",
  border: "border",
  foreground: "foreground",
  mutedForeground: "muted-foreground",
  primary: "primary",
} as const satisfies Record<keyof ThemeSwatch, string>;

const STYLE_TOKENS = {
  radius: "radius",
  bodyFont: "typeface-body",
  headingFont: "typeface-heading",
  headingWeight: "heading-weight",
  headingTracking: "heading-tracking",
  iconStroke: "icon-stroke",
  spacing: "spacing",
  shadowXs: "elevation-xs",
  shadowSm: "elevation-sm",
  shadowMd: "elevation-md",
  shadowLg: "elevation-lg",
} as const satisfies Record<keyof ThemeStyle, string>;

const TODAY_ONLY_TOKENS: readonly string[] = ["spacing", "heading-weight", "heading-tracking"];

const tokenOfStyle = new Map<string, string>(Object.entries(STYLE_TOKENS));

const SANS = "ui-sans-serif, system-ui, sans-serif";
const SERIF = "ui-serif, Georgia, serif";

const EXPECTED_STYLE = {
  syncyomi: ["Inter Variable", "Inter Variable", SANS, "0.5rem", "2", "0.25rem", "600", "normal"],
  sakura: ["Nunito Variable", "Nunito Variable", SANS, "0.875rem", "2", "0.265rem", "700", "normal"],
  matcha: ["DM Sans Variable", "DM Sans Variable", SANS, "0.625rem", "1.75", "0.25rem", "600", "normal"],
  ember: ["Inter Variable", "Fraunces Variable", SERIF, "0.375rem", "2", "0.25rem", "600", "-0.01em"],
  tide: ["Geist Variable", "Geist Variable", SANS, "0.75rem", "1.5", "0.265rem", "600", "-0.015em"],
  dusk: ["Inter Variable", "Space Grotesk Variable", SANS, "0.125rem", "1.75", "0.25rem", "500", "-0.02em"],
} as const satisfies Record<ColorThemeId, readonly string[]>;

const TAILWIND_SHADOWS = {
  shadowXs: "0 1px 2px 0 #0000000d",
  shadowSm: "0 1px 3px 0 #0000001a, 0 1px 2px -1px #0000001a",
  shadowMd: "0 4px 6px -1px #0000001a, 0 2px 4px -2px #0000001a",
  shadowLg: "0 10px 15px -3px #0000001a, 0 4px 6px -4px #0000001a",
};

const FLAT = "0 0 #0000";

const styleOf = (id: ColorThemeId): ThemeStyle => {
  const theme = COLOR_THEMES.find((candidate) => candidate.id === id);
  if (!theme) throw new Error(`No theme ${id}`);
  return theme.style;
};

const styleTokensOf = (tokens: Tokens): Record<string, string | undefined> =>
  Object.fromEntries(Object.entries(STYLE_TOKENS).map(([styleKey, token]) => [styleKey, tokens[token]]));

const MODES: readonly ResolvedTheme[] = ["light", "dark"];

const cases = COLOR_THEMES.flatMap((theme) => MODES.map((mode) => ({ id: theme.id, mode, theme })));

describe("colour themes", () => {
  it.each(cases)("$id $mode meets WCAG AA contrast", ({ id, mode }) => {
    const tokens = tokensFor(id, mode);

    const failures = PAIRS.flatMap(({ foreground, background, minimum }) => {
      const ratio = contrast(tokens[foreground] ?? "", tokens[background] ?? "");
      return ratio < minimum ? [`--${foreground} on --${background}: ${ratio.toFixed(2)} < ${minimum}`] : [];
    });
    expect(failures).toEqual([]);
  });

  it.each(cases)("$id $mode previews with its own colours", ({ id, mode, theme }) => {
    const tokens = tokensFor(id, mode);

    const expected = Object.fromEntries(
      Object.entries(SWATCH_TOKENS).map(([swatchKey, token]) => [swatchKey, tokens[token]]),
    );
    expect(theme.swatches[mode]).toEqual(expected);
  });

  it.each(COLOR_THEMES.map((theme) => ({ id: theme.id })))(
    "$id has the fonts, radius, icon stroke, density and headings it was designed with",
    ({ id }) => {
      const [body, heading, fallback, radius, iconStroke, spacing, headingWeight, headingTracking] = EXPECTED_STYLE[id];
      const style = styleOf(id);

      expect(style).toMatchObject({
        bodyFont: `"${body}", ${SANS}`,
        headingFont: `"${heading}", ${fallback}`,
        radius,
        iconStroke,
        spacing,
        headingWeight,
        headingTracking,
      });
    },
  );

  it.each(COLOR_THEMES.filter((theme) => theme.id !== "syncyomi").map((theme) => ({ id: theme.id, theme })))(
    "$id sets its style once for both modes",
    ({ id, theme }) => {
      const base = block(themeBlocks, `:root[data-theme="${id}"]`);
      const dark = block(themeBlocks, `.dark[data-theme="${id}"]`);

      expect(styleTokensOf(base)).toEqual(theme.style);
      expect(Object.values(styleTokensOf(dark)).filter(Boolean)).toEqual([]);
    },
  );

  it("keeps the default theme's style exactly as it was", () => {
    const root = block(indexBlocks, ":root");
    const declared = Object.fromEntries(
      Object.entries(styleOf("syncyomi")).filter(
        ([styleKey]) => !TODAY_ONLY_TOKENS.includes(tokenOfStyle.get(styleKey) ?? ""),
      ),
    );

    expect([...themeBlocks.keys()].filter((selector) => selector.includes("syncyomi"))).toEqual([]);
    expect(styleTokensOf(root)).toEqual(declared);
    expect(TODAY_ONLY_TOKENS.filter((token) => token in root)).toEqual([]);
    expect(declared).toMatchObject(TAILWIND_SHADOWS);
  });

  it("gives each theme its own surface", () => {
    expect(styleOf("matcha")).toMatchObject(TAILWIND_SHADOWS);
    expect(styleOf("ember")).toMatchObject({ shadowXs: FLAT, shadowSm: FLAT });
    expect(styleOf("ember").shadowMd).not.toBe(FLAT);
    expect(styleOf("dusk")).toMatchObject({ shadowXs: FLAT, shadowSm: FLAT, shadowMd: FLAT, shadowLg: FLAT });
    const sakura = styleOf("sakura");
    expect(sakura.shadowSm).not.toBe(TAILWIND_SHADOWS.shadowSm);
    expect([sakura.shadowMd, sakura.shadowLg]).toEqual([sakura.shadowSm, sakura.shadowSm]);
    expect(styleOf("tide").shadowSm).not.toBe(TAILWIND_SHADOWS.shadowSm);
  });

  it("applies the same themes before first paint", () => {
    const listed = /var colorThemes = (\[[^\]]*\]);/.exec(indexHtml)?.[1] ?? "[]";

    expect(JSON.parse(listed)).toEqual(COLOR_THEMES.map((theme) => theme.id).filter((id) => id !== "syncyomi"));
  });
});
