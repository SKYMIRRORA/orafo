/** Honest labels for 灵感广场: community feed vs built-in design samples. */
export type InspirationExploreCopy = {
  introTitle: string;
  introBlurb: string;
  designSamplesHeading: string;
  designSamplesCountUnit: string;
  designSamplesEmptyTitle: string;
};

export function inspirationExploreCopy(): InspirationExploreCopy {
  return {
    introTitle: "灵感",
    introBlurb: "上方为社区公开作品；下方为内置设计参考（非社区投稿），可点进画布继续做。",
    designSamplesHeading: "设计参考示例",
    designSamplesCountUnit: "个设计参考",
    designSamplesEmptyTitle: "没有匹配的设计参考",
  };
}
