const PLURAL_RULES = new Intl.PluralRules("en-US");
const NUMBER_FORMAT = new Intl.NumberFormat("en-US");

export const formatCount = (count: number): string => NUMBER_FORMAT.format(count);

export const countOf = (count: number, one: string, other: string): string =>
  `${NUMBER_FORMAT.format(count)} ${PLURAL_RULES.select(count) === "one" ? one : other}`;
