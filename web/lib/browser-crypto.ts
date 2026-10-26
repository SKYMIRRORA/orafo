type RandomUUIDSource = {
  randomUUID?: () => string;
  getRandomValues?: (bytes: Uint8Array<ArrayBuffer>) => Uint8Array<ArrayBuffer>;
};

// HTTP LAN origins expose getRandomValues, but randomUUID requires a secure context.
// Install before the app modules run so existing entity and request IDs stay UUID v4.
export function installBrowserRandomUUID(source: RandomUUIDSource | undefined): void {
  if (typeof source?.randomUUID === "function") return;
  if (typeof source?.getRandomValues !== "function") {
    throw new Error("浏览器缺少安全随机数能力，请更换浏览器后重试");
  }
  const randomValues = source.getRandomValues.bind(source);
  Object.defineProperty(source, "randomUUID", {
    configurable: true,
    writable: true,
    value: () => {
      const bytes = new Uint8Array(16);
      randomValues(bytes);
      bytes[6] = (bytes[6] & 0x0f) | 0x40;
      bytes[8] = (bytes[8] & 0x3f) | 0x80;
      const hex = Array.from(bytes, byte => byte.toString(16).padStart(2, "0")).join("");
      return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
    },
  });
}

installBrowserRandomUUID(globalThis.crypto);
