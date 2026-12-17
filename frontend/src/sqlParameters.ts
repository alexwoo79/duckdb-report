function isIdentifierStart(character: string): boolean {
  return character === "_" || /[A-Za-z]/.test(character);
}

function isIdentifierPart(character: string): boolean {
  return isIdentifierStart(character) || /[0-9]/.test(character);
}

function skipQuoted(query: string, start: number, quote: string): number {
  for (let index = start + 1; index < query.length; index += 1) {
    if (query[index] !== quote) continue;
    if (query[index + 1] === quote) {
      index += 1;
      continue;
    }
    return index + 1;
  }
  return query.length;
}

function skipBlockComment(query: string, start: number): number {
  let depth = 1;
  let index = start + 2;
  while (index < query.length && depth > 0) {
    if (query[index] === "/" && query[index + 1] === "*") {
      depth += 1;
      index += 2;
    } else if (query[index] === "*" && query[index + 1] === "/") {
      depth -= 1;
      index += 2;
    } else {
      index += 1;
    }
  }
  return index;
}

function dollarQuoteDelimiter(query: string, start: number): string {
  if (query[start] !== "$") return "";
  if (query[start + 1] === "$") return "$$";
  if (!isIdentifierStart(query[start + 1] ?? "")) return "";
  let index = start + 2;
  while (index < query.length) {
    if (query[index] === "$") return query.slice(start, index + 1);
    if (!isIdentifierPart(query[index])) return "";
    index += 1;
  }
  return "";
}

function skipDollarQuote(
  query: string,
  start: number,
  delimiter: string,
): number {
  const contentStart = start + delimiter.length;
  const end = query.indexOf(delimiter, contentStart);
  return end < 0 ? query.length : end + delimiter.length;
}

export function extractSQLParameters(query: string): string[] {
  const result: string[] = [];
  const seen = new Set<string>();
  for (let index = 0; index < query.length; ) {
    const character = query[index];
    if (character === "'" || character === '"') {
      index = skipQuoted(query, index, character);
      continue;
    }
    if (character === "-" && query[index + 1] === "-") {
      const newline = query.indexOf("\n", index + 2);
      index = newline < 0 ? query.length : newline + 1;
      continue;
    }
    if (character === "/" && query[index + 1] === "*") {
      index = skipBlockComment(query, index);
      continue;
    }
    if (character === "$") {
      const delimiter = dollarQuoteDelimiter(query, index);
      if (delimiter) {
        index = skipDollarQuote(query, index, delimiter);
        continue;
      }
      let next = index + 1;
      if (isIdentifierStart(query[next] ?? "")) {
        next += 1;
        while (next < query.length && isIdentifierPart(query[next])) {
          next += 1;
        }
        const name = query.slice(index + 1, next);
        if (!seen.has(name)) {
          seen.add(name);
          result.push(name);
        }
        index = next;
        continue;
      }
    }
    index += 1;
  }
  return result;
}
