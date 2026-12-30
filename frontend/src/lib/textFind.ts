/** Portty 31 (FILE-04): where query is in text, as plain text. A pattern does it because it alone ignores capitals and keeps the places: İ gets longer in lower case. */
export const findAll = (text: string, query: string, caseSensitive: boolean): number[] =>
  query ? Array.from(text.matchAll(new RegExp(query.replace(/[\\^$.*+?()[\]{}|/]/g, '\\$&'), caseSensitive ? 'gu' : 'giu')), (m) => m.index) : []
