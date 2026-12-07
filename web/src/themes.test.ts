/// <reference types="node" />
import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { COLOR_THEMES, type ColorThemeId, type ResolvedTheme, type ThemeSwatch } from "@/store/themeStore";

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

  it("applies the same themes before first paint", () => {
    const listed = /var colorThemes = (\[[^\]]*\]);/.exec(indexHtml)?.[1] ?? "[]";

    expect(JSON.parse(listed)).toEqual(COLOR_THEMES.map((theme) => theme.id).filter((id) => id !== "syncyomi"));
  });
});
