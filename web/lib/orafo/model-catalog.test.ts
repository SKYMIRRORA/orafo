import { describe, expect, it } from "vitest";
import { activeIntents, applyCatalog, audioCardModels, deskSections, fallbackCatalog, IMAGE_INTENTS, isPurchasableModel, pickModel, readyUpstream, studioHint, toggleIntent, VIDEO_INTENTS, type CatalogModel } from "./model-catalog";

const recorded = ["seedance-2.5", "seedance-2.5-sample", "seedance-2.0", "wan-3.0", "wan-3.0-prime", "vidu-q4", "minimax-h3", "minimax-h3-highspeed", "minimax-h3-lite", "minimax-h3-max", "seedream-5.0-pro", "image-01", "image-01-live", "qwen-image-3.0-pro", "qwen-image-3.0", "qwen-image-2.1", "seed-audio-1.0", "minimax-speech-2.8-hd", "minimax-speech-2.8-turbo", "minimax-speech-2.6-hd", "minimax-speech-2.6-turbo", "eleven-v3", "eleven-music-v3", "mureka-v8", "qwen3-tts"];

describe("model catalog", () => {
  it("keeps the 2026-10-28 menu and does not mark the fallback ready", () => {
    const list = fallbackCatalog();
    expect(list.map(item => item.id)).toEqual(recorded);
    expect(list.every(item => !item.ready && item.recordedOn === "2026-10-28")).toBe(true);
  });

  it("uses the server list, including a configured model that is not in the fallback", () => {
    const remote = [{ id: "configured-image", modality: "image", name: "studio-image", summary: "当前已接入的出图模型", wait: "", ready: true, capability: "image.generate", configuredModel: "studio-image", recordedOn: "2026-10-18" }] as CatalogModel[];
    expect(applyCatalog(remote).map(item => item.id)).toEqual(["configured-image"]);
    expect(applyCatalog(undefined).map(item => item.id)).toEqual(recorded);
    expect(applyCatalog(undefined, [{ id: "image.generate", model: "image-01", available: true }]).find(item => item.id === "image-01")?.ready).toBe(true);
    expect(applyCatalog(undefined, [{ id: "image.generate", model: "studio-image", available: true }]).some(item => item.id === "configured-image" && item.ready)).toBe(true);
    expect(applyCatalog(undefined, [{ id: "audio.seed", model: "seed-audio-1.0", available: true }]).find(item => item.id === "seed-audio-1.0")?.ready).toBe(true);
    expect(applyCatalog(undefined, [{ id: "audio.seed", model: "seed-audio-1.0", available: true }]).find(item => item.id === "mureka-v8")?.ready).toBe(false);
  });

  it("groups the model desk by vendor and keeps unnamed channel models out", () => {
    const desk = {
      vendors: [{ id: "minimax", name: "MiniMax", count: 1 }, { id: "lib", name: "Lib", count: 1 }],
      models: [
        { id: "image-01", modality: "image" as const, name: "image-01", summary: "", wait: "", ready: true, recordedOn: "2026-10-18", vendor: "minimax", tags: "image", nameRule: 0, status: 1, syncOfficial: 1, endpoints: ["image.generate"], upstream: "image-01", boundChannels: [{ name: "出图", type: "image" }], missing: false },
        { id: "lib-image", modality: "image" as const, name: "Lib Image", summary: "", wait: "", ready: false, recordedOn: "2026-10-18", vendor: "lib", tags: "image", nameRule: 0, status: 1, syncOfficial: 1, endpoints: [], boundChannels: [], missing: false },
        { id: "configured-image", modality: "image" as const, name: "studio-image", summary: "", wait: "", ready: true, recordedOn: "2026-10-18", vendor: "", tags: "", nameRule: 0, status: 1, syncOfficial: 0, endpoints: [], boundChannels: [], missing: true },
      ],
      missing: ["studio-image"],
    };
    const sections = deskSections(desk);
    expect(sections.map(section => section.name)).toEqual(["MiniMax", "Lib"]);
    expect(sections[0]?.models.map(model => model.id)).toEqual(["image-01"]);
    expect(sections.some(section => section.models.some(model => model.missing))).toBe(false);
  });

  it('does not recreate disabled, unavailable or removed models through capability fallbacks', () => {
    const unavailable = [{ ...fallbackCatalog().find(item => item.id === 'image-01')!, ready: false }];
    expect(applyCatalog(unavailable, [{ id: 'image.generate', model: 'image-01', available: true }])[0].ready).toBe(false);
    expect(applyCatalog([], [{ id: 'image.generate', model: 'image-01', available: true }])).toEqual([]);
    const audio = fallbackCatalog().filter(item => item.modality === 'audio' && item.id !== 'seed-audio-1.0');
    expect(audioCardModels(audio).some(item => item.id === 'seed-audio-1.0')).toBe(false);
  });
  it.each([
    ['minimax-h3-highspeed','video.generate','MiniMax-H3-Highspeed'],
    ['minimax-h3-lite','video.generate','MiniMax-H3-Lite'],
    ['minimax-speech-2.6-hd','audio.minimax-2.6-hd','speech-2.6-hd'],
    ['minimax-speech-2.6-turbo','audio.minimax-2.6-turbo','speech-2.6-turbo'],
    ['qwen3-tts','audio.tts','qwen-audio-3.0-tts-plus'],
  ])('only matches the exact available capability for %s', (id,capability,model) => {
    expect(applyCatalog(undefined,[{id:capability,model,available:true}]).find(item=>item.id===id)).toMatchObject({ready:true,capability,configuredModel:model});
    expect(applyCatalog(undefined,[{id:capability,model,available:false}]).find(item=>item.id===id)?.ready).toBe(false);
    expect(applyCatalog(undefined,[{id:capability,model:model+'-other',available:true}]).find(item=>item.id===id)?.ready).toBe(false);
    expect(applyCatalog([], [{id:capability,model,available:true}])).toEqual([]);
  });

  it("picks a purchasable ready model ahead of the first recorded name", () => {
    const models = fallbackCatalog().map(item => item.id === "image-01" ? { ...item, ready: true, purchasable: true, capability: "image.generate" } : item);
    expect(pickModel(models, "image")?.id).toBe("image-01");
    expect(pickModel(models, "image", "seedream-5.0-pro")?.id).toBe("seedream-5.0-pro");
    expect(pickModel(models, "audio")?.id).toBe("seed-audio-1.0");
    const card = audioCardModels(models);
    expect(card.map(item => item.id)).toEqual(["seed-audio-1.0", "minimax-speech-2.8-hd", "minimax-speech-2.8-turbo", "eleven-v3", "eleven-music-v3", "mureka-v8"]);
    expect(card[0]?.summary).toBe("多模态音频生成，支持人声、音效、音乐一体化创作");
    expect(card.some(item => item.id === "qwen3-tts")).toBe(false);
  });

  it("keeps fixture-only and placeholder rows off the purchasable path (G-03/G-04)", () => {
    const remote = [
      { id: "seedance-2.5", modality: "video", name: "Seedance 2.5", summary: "", wait: "2min", ready: true, fixtureOnly: true, purchasable: false, recordedOn: "2026-10-28" },
      { id: "minimax-h3", modality: "video", name: "Minimax H3", summary: "", wait: "2min", ready: true, purchasable: true, capability: "video.generate", configuredModel: "MiniMax-H3", recordedOn: "2026-10-28" },
      { id: "lib-image", modality: "image", name: "Lib Image", summary: "", wait: "", ready: true, placeholder: true, purchasable: false, recordedOn: "2026-10-28" },
    ] as CatalogModel[];
    const list = applyCatalog(remote);
    expect(list.map(item => item.id)).toEqual(["seedance-2.5", "minimax-h3"]);
    expect(list.find(item => item.id === "seedance-2.5")).toMatchObject({ ready: true, fixtureOnly: true, purchasable: false });
    expect(isPurchasableModel(list.find(item => item.id === "seedance-2.5"))).toBe(false);
    expect(pickModel(list, "video")?.id).toBe("minimax-h3");
    expect(studioHint(list.find(item => item.id === "seedance-2.5"))).toContain("演示");
    expect(studioHint({ id: "lib-image", modality: "image", name: "Lib Image", summary: "", wait: "", ready: false, placeholder: true, recordedOn: "2026-10-28" })).toContain("占位");
    expect(readyUpstream(list, "seedance-2.5")).toBeUndefined();
    expect(readyUpstream(list, "minimax-h3")).toBe("MiniMax-H3");
  });

  it("toggles intent lines without dropping the rest of the sentence", () => {
    const limit = 2000;
    const once = toggleIntent("锈蚀的阀门堆在地上。", IMAGE_INTENTS[0].text, true, limit);
    expect(once.startsWith(IMAGE_INTENTS[0].text)).toBe(true);
    expect(activeIntents(once, IMAGE_INTENTS)).toEqual(["texture"]);
    expect(toggleIntent(once, IMAGE_INTENTS[0].text, false, limit)).toBe("锈蚀的阀门堆在地上。");
    expect(toggleIntent("短", VIDEO_INTENTS[1].text, true, 4)).toBe(`${VIDEO_INTENTS[1].text}\n短`.slice(0, 4));
  });

  it("tells image, video and audio apart when the channel is or is not ready", () => {
    expect(studioHint({ id: "image-01", modality: "image", name: "image-01", summary: "", wait: "", ready: true, capability: "image.generate", recordedOn: "2026-10-18" })).toContain("出图");
    expect(studioHint({ id: "minimax-h3", modality: "video", name: "Minimax H3", summary: "", wait: "", ready: true, capability: "video.generate", recordedOn: "2026-10-18" })).toContain("视频模型");
    expect(studioHint({ id: "qwen3-tts", modality: "audio", name: "千问配音", summary: "", wait: "", ready: true, capability: "audio.tts", recordedOn: "2026-10-18" })).toContain("千问配音");
    expect(studioHint({ id: "seedance-2.5", modality: "video", name: "Seedance 2.5", summary: "", wait: "2min", ready: false, recordedOn: "2026-10-18" })).toContain("还没接上");
    expect(readyUpstream([{ id: "minimax-h3-max", modality: "video", name: "Minimax H3 Max", summary: "", wait: "", ready: true, configuredModel: "MiniMax-H3-Max", recordedOn: "2026-10-18" }], "minimax-h3-max")).toBe("MiniMax-H3-Max");
    expect(readyUpstream([{ id: "lib-image", modality: "image", name: "Lib Image", summary: "", wait: "", ready: false, recordedOn: "2026-10-18" }], "lib-image")).toBeUndefined();
  });
});
