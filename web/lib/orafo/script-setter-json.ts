/** Additional wire checks for the typed setter's already parsed three-field
 * reply. This is not a general JSON parser: JSON.parse and the reply schema
 * must have accepted the full syntax and shape before this function is called. */
export function assertScriptSetterReplyJSON(raw: string, parsed: { reply: string; document: string | null; issues: string[] }): void {
  const text = [parsed.reply, parsed.document, ...parsed.issues];
  if (text.some(value => value !== null && Array.from(value).some(character => {
    const point = character.codePointAt(0)!;
    return point >= 0xd800 && point <= 0xdfff;
  }))) throw new Error('Invalid Unicode in script setter reply');

  // JSON.parse keeps the last duplicate key. Scan root key tokens from the
  // original JSON, decoding escapes before comparison, so issues cannot be
  // shadowed by a second issues/iss\u0075es field. Quoted punctuation is data.
  let depth = 0, expectsKey = false;
  const keys = new Set<string>();
  for (let i = 0; i < raw.length; i++) {
    const character = raw[i];
    if (character === '"') {
      let end = i + 1;
      while (end < raw.length) {
        if (raw[end] === '\\') end += 2;
        else if (raw[end] === '"') break;
        else end++;
      }
      if (depth === 1 && expectsKey) {
        const key = JSON.parse(raw.slice(i, end + 1)) as string;
        if (keys.has(key)) throw new Error('Duplicate script setter reply field');
        keys.add(key); expectsKey = false;
      }
      i = end;
    } else if (character === '{' || character === '[') {
      depth++;
      if (depth === 1) expectsKey = true;
    } else if (character === '}' || character === ']') depth--;
    else if (character === ',' && depth === 1) expectsKey = true;
  }
}
