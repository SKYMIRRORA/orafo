export function parseEnvFile(text) {
  const values = {};
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    const index = line.indexOf("=");
    if (index <= 0) continue;
    const key = line.slice(0, index).trim();
    let value = line.slice(index + 1).trim();
    const quote = value[0];
    if ((quote === '"' || quote === "'") && value.length >= 2 && value.endsWith(quote)) {
      value = value.slice(1, -1);
      if (quote === '"') value = value.replace(/\\"/g, '"').replace(/\\\\/g, "\\");
    }
    values[key] = value;
  }
  return values;
}

export function serializeEnvFile(values) {
  return Object.entries(values)
    .map(([key, value]) => {
      const text = String(value ?? "");
      return /[\s"'#]/.test(text) ? `${key}="${text.replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"` : `${key}=${text}`;
    })
    .join("\n") + "\n";
}
